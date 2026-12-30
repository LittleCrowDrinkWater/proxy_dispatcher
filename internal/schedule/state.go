package schedule

import (
	"slices"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/settings"
)

// State 是为一个服务做决策所需的全部信息。
type State struct {
	Policy      settings.Policy
	Sensitivity settings.Sensitivity
	// Current 为空表示没有选中出口，请求正在被拒绝
	Current string
	// IsPinned 表示 Current 由用户选定，失效之前不能换走
	IsPinned   bool
	Candidates []outlet.Candidate
	Tracker    *Tracker
	LastSwitch time.Time
	Now        time.Time
	// Exhausted 表示候选都已检测过，不需要再搜索
	Exhausted bool
	// NeedsEverySite 表示服务包含各种网站，有网站打不开的出口不适合它
	NeedsEverySite bool
	// IsReordered 表示用户刚改了来源的顺序，不等当前出口失效就按新的顺序选择
	IsReordered bool
	// IsDirectUnsupported 表示直连所在的地区不能使用这个服务
	IsDirectUnsupported bool
}

// Accepts 表示出口正常，并且适合这个服务。
func (state State) Accepts(name string) bool {
	status := state.Tracker.Status(name)
	return status.IsHealthy(state.Now) && !status.IsUnreliable(state.Sensitivity, state.Now) && !(state.NeedsEverySite && status.IsPartial)
}

func (state State) isDirect(name string) bool {
	return slices.ContainsFunc(state.Candidates, func(candidate outlet.Candidate) bool {
		return candidate.Name == name && candidate.Kind == outlet.KindDirect
	})
}
