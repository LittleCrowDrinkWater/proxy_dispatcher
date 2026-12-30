package schedule

import (
	"cmp"
	"slices"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/settings"
)

// Decide 决定一个服务接下来使用哪个出口。
func Decide(state State) Decision {
	index := slices.IndexFunc(state.Candidates, func(candidate outlet.Candidate) bool { return candidate.Name == state.Current })
	if index < 0 && state.Current != "" {
		return replace(state, ReasonExcluded)
	}
	if index < 0 {
		return replace(state, ReasonNoOutlet)
	}
	// 换了网络就可能变得不能用，这时手动固定的直连也要换走
	if state.IsDirectUnsupported && state.isDirect(state.Current) {
		return replace(state, ReasonRegion)
	}
	status := state.Tracker.Status(state.Current)
	if status.Failures >= toleranceOf(state.Sensitivity).failures {
		if status.Verdict == probe.VerdictUnstable {
			return replace(state, ReasonUnstable)
		}
		return replace(state, ReasonFailed)
	}
	if status.IsUnreliable(state.Sensitivity, state.Now) {
		return replace(state, ReasonUnstable)
	}
	if state.Candidates[index].IsManualOnly && !state.IsPinned {
		return replace(state, ReasonManualOnly)
	}
	// 用户固定的出口只是打不开个别网站时，尊重用户的选择
	if state.NeedsEverySite && status.IsPartial && !state.IsPinned {
		return replace(state, ReasonPartial)
	}
	// 当前出口刚失败过一次时先弄清是不是断网，断网时检测其他来源没有意义
	if state.IsReordered && !state.IsPinned && status.Failures == 0 {
		if decision := followNewOrder(state, state.Candidates[index]); decision.Action != ActionKeep {
			return decision
		}
	}
	return improve(state, state.Candidates[index])
}

// followNewOrder 换到更靠前的来源。直连不参与来源的排序，正在使用时不换走，也不借这个机会换上。
func followNewOrder(state State, current outlet.Candidate) Decision {
	if state.Policy == settings.PolicyLowestLatency || current.Kind == outlet.KindDirect {
		return Decision{Action: ActionKeep}
	}
	hasPreferred := false
	for _, candidate := range Rank(state) {
		if candidate.Kind == outlet.KindDirect || candidate.Source == current.Source || candidate.Tier >= current.Tier {
			continue
		}
		if state.Accepts(candidate.Name) {
			return Decision{Action: ActionSwitch, Outlet: candidate.Name, Reason: ReasonReordered}
		}
		hasPreferred = true
	}
	if hasPreferred && !state.Exhausted {
		return Decision{Action: ActionSearch, Reason: ReasonReordered}
	}
	return Decision{Action: ActionKeep}
}

func replace(state State, reason Reason) Decision {
	ranked := Rank(state)
	for _, candidate := range ranked {
		if candidate.Name != state.Current && state.Accepts(candidate.Name) {
			return Decision{Action: ActionSwitch, Outlet: candidate.Name, Reason: reason}
		}
	}
	if !state.Exhausted {
		return Decision{Action: ActionSearch, Reason: reason}
	}
	// 没有完全合适的，依次退而求其次：只是打不开个别网站的，然后是时好时坏的。同一档里优先保留当前出口
	hasFailed := reason == ReasonFailed || reason == ReasonUnstable || reason == ReasonPartial
	for _, isGoodEnough := range []func(Status, time.Time) bool{Status.IsHealthy, Status.IsUsable} {
		if hasFailed && isGoodEnough(state.Tracker.Status(state.Current), state.Now) {
			return Decision{Action: ActionKeep}
		}
		for _, candidate := range ranked {
			if isGoodEnough(state.Tracker.Status(candidate.Name), state.Now) {
				return Decision{Action: ActionSwitch, Outlet: candidate.Name, Reason: reason}
			}
		}
	}
	// 拒绝请求是为了防止意外直连，而这个服务本来就允许直连
	if hasFailed && state.isDirect(state.Current) {
		return Decision{Action: ActionKeep}
	}
	return Decision{Action: ActionReject, Reason: reason}
}

func improve(state State, current outlet.Candidate) Decision {
	keep, limits := Decision{Action: ActionKeep}, toleranceOf(state.Sensitivity)
	if state.IsPinned || state.Policy == settings.PolicySticky || state.Now.Sub(state.LastSwitch) < limits.pause {
		return keep
	}
	for _, candidate := range Rank(state) {
		status := state.Tracker.Status(candidate.Name)
		if candidate.Name == current.Name || !state.Accepts(candidate.Name) {
			continue
		}
		healthyFor, currentStatus := state.Now.Sub(status.HealthySince), state.Tracker.Status(current.Name)
		switch state.Policy {
		case settings.PolicyPreferOrder:
			if candidate.Tier < current.Tier && healthyFor >= limits.recovery {
				return Decision{Action: ActionSwitch, Outlet: candidate.Name, Reason: ReasonPreferred}
			}
			// 同一来源的节点平时不来回换，除非正在使用的已经慢到影响使用
			if candidate.Tier == current.Tier && currentStatus.isSluggishBeside(status, state.Now) {
				return Decision{Action: ActionSwitch, Outlet: candidate.Name, Reason: ReasonFaster}
			}
		case settings.PolicyLowestLatency:
			if limits.isMuchFaster(status, currentStatus) && healthyFor >= limits.pause {
				return Decision{Action: ActionSwitch, Outlet: candidate.Name, Reason: ReasonFaster}
			}
		}
	}
	return keep
}

// Best 返回按策略最合适的正常出口，没有时返回空。
func Best(state State) string {
	for _, candidate := range Rank(state) {
		if state.Accepts(candidate.Name) {
			return candidate.Name
		}
	}
	return ""
}

func (limits tolerance) isMuchFaster(candidate, current Status) bool {
	if candidate.Delay == 0 || current.Delay == 0 {
		return false
	}
	return float64(candidate.Delay) <= float64(current.Delay)*limits.fasterRatio && current.Delay-candidate.Delay >= limits.fasterGain
}

// Rank 按优先顺序排列可以自动选择的候选：先按来源的先后（lowest_latency 不看先后），同级之内把最近失败和
// 没有响应的排到后面，其余按预计的等待时间排序。同一来源的节点不按它们在订阅里的顺序。
func Rank(state State) []outlet.Candidate {
	ranked := slices.DeleteFunc(slices.Clone(state.Candidates), func(candidate outlet.Candidate) bool {
		return candidate.IsManualOnly || (state.IsDirectUnsupported && candidate.Kind == outlet.KindDirect)
	})
	slices.SortStableFunc(ranked, func(left, right outlet.Candidate) int {
		if state.Policy != settings.PolicyLowestLatency {
			if order := cmp.Compare(left.Tier, right.Tier); order != 0 {
				return order
			}
		}
		leftStatus, rightStatus := state.Tracker.Status(left.Name), state.Tracker.Status(right.Name)
		return cmp.Or(
			cmp.Compare(state.conditionRank(leftStatus), state.conditionRank(rightStatus)),
			cmp.Compare(leftStatus.expectedWait(state.Now), rightStatus.expectedWait(state.Now)),
		)
	})
	return ranked
}

func (state State) conditionRank(status Status) int {
	switch {
	case status.IsUnresponsive():
		return 2
	case status.hasFailedRecently(state.Now) || status.HasMissed() || (state.NeedsEverySite && status.IsPartial):
		return 1
	default:
		return 0
	}
}
