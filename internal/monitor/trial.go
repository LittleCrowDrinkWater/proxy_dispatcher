package monitor

import (
	"context"
	"slices"
	"sync"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/schedule"
	"proxy_dispatcher/internal/settings"
)

const (
	// trialLimit 限制一轮里试几批出口，都没有通过时下一轮继续，避免一个服务占用太久
	trialLimit = 4
	trialSize  = 3

	confirmationLifetime = time.Minute
	loadLifetime         = 10 * time.Minute
	// loadGrace 是最快的下载完之后，再等其他出口多久。没有下载完的一定更慢，等下去只会耽误切换
	loadGrace = 500 * time.Millisecond
)

// vet 在换出口之前确认它稳定、并且不比其他候选慢很多。返回真正要换上的出口，返回空表示要重新决策。
func (monitor *Monitor) vet(ctx context.Context, service *serviceState, decision schedule.Decision, attempt int) (string, error) {
	name := decision.Outlet
	if name == outlet.DirectName {
		isPermitted, err := monitor.permits(ctx, service, name)
		if err != nil || !isPermitted {
			return "", err
		}
		return name, nil
	}
	// 明知有缺陷、只是没有更好的选择，不用再查
	if !monitor.stateOf(service).Accepts(name) || monitor.isProven(name) {
		return name, nil
	}
	if attempt >= trialLimit {
		return "", nil
	}
	return "", monitor.try(ctx, service, decision)
}

// isProven 表示出口刚通过稳定性检查，也比较过下载快慢，可以直接换上。
func (monitor *Monitor) isProven(name string) bool {
	status := monitor.tracker.Status(name)
	return monitor.isConfirmed(name) && monitor.now().Sub(status.LoadedAt) < loadLifetime
}

func (monitor *Monitor) isConfirmed(name string) bool {
	return monitor.now().Sub(monitor.tracker.Status(name).ConfirmedAt) < confirmationLifetime
}

// try 同时检查几个候选，再让通过的各下载一小段数据。延迟低的节点带宽可能只有别的十分之一，只看延迟会换到很慢的。
func (monitor *Monitor) try(ctx context.Context, service *serviceState, decision schedule.Decision) error {
	size := trialSize
	if decision.Reason == schedule.ReasonFaster {
		size = 1
	}
	candidates := monitor.trials(service, decision.Outlet, size)
	jobs := monitor.trialJobs(candidates)
	if _, err := monitor.inspect(ctx, jobs); err != nil {
		return err
	}
	monitor.confirmCoverage(jobs)
	state := monitor.stateOf(service)
	return monitor.compareLoads(ctx, slices.DeleteFunc(candidates, func(candidate outlet.Candidate) bool {
		return !state.Accepts(candidate.Name) || monitor.isProven(candidate.Name)
	}))
}

// trials 选出和 first 同一级、值得一试的候选，first 为空时从最靠前的一级里选。
func (monitor *Monitor) trials(service *serviceState, first string, size int) []outlet.Candidate {
	ranked := schedule.Rank(monitor.stateOf(service))
	if index := slices.IndexFunc(ranked, func(candidate outlet.Candidate) bool { return candidate.Name == first }); index > 0 {
		chosen := ranked[index]
		ranked = slices.Insert(slices.Delete(ranked, index, index+1), 0, chosen)
	}
	var selected []outlet.Candidate
	for _, candidate := range ranked {
		if candidate.Name != first && !monitor.isWorthTrying(service, candidate) {
			continue
		}
		isSameTier := len(selected) == 0 || candidate.Tier == selected[0].Tier || service.policy == settings.PolicyLowestLatency
		if isSameTier && len(selected) < size {
			selected = append(selected, candidate)
		}
	}
	return selected
}

func (monitor *Monitor) isWorthTrying(service *serviceState, candidate outlet.Candidate) bool {
	status := monitor.tracker.Status(candidate.Name)
	now := monitor.now()
	hasJustFailed := status.Failures > 0 && now.Sub(status.CheckedAt) < monitor.options.Timing.SearchInterval
	return candidate.Name != service.current && candidate.Kind != outlet.KindDirect && !status.IsUnresponsive() && !status.IsUnreliable(service.sensitivity, now) && !hasJustFailed
}

func (monitor *Monitor) trialJobs(candidates []outlet.Candidate) []inspectionJob {
	var jobs []inspectionJob
	for _, candidate := range candidates {
		if !monitor.isConfirmed(candidate.Name) {
			jobs = append(jobs, inspectionJob{target: candidate.Outlet, isStrict: true})
		}
	}
	return jobs
}

// confirmCoverage 让新出口有一个网站打不开就算不合适：宁可换一个候选，也不冒险。
func (monitor *Monitor) confirmCoverage(jobs []inspectionJob) {
	for _, job := range jobs {
		if monitor.coverage.isMissing(job.target.Name, 1, monitor.now()) {
			monitor.coverage.confirm(job.target.Name)
			monitor.tracker.RecordPartial(job.target.Name, true)
		}
	}
}

func (monitor *Monitor) compareLoads(ctx context.Context, candidates []outlet.Candidate) error {
	var mutex sync.Mutex
	loads := make(map[string]time.Duration, len(candidates))
	comparison, cancel := context.WithCancel(ctx)
	defer cancel()
	err := useSlots(ctx, monitor, candidates, func(candidate outlet.Candidate) string { return candidate.Name }, func(port int, candidate outlet.Candidate) {
		started := time.Now()
		load := monitor.inspector.MeasureLoad(comparison, port)
		if load > 0 {
			time.AfterFunc(loadGrace, cancel)
		} else if comparison.Err() != nil {
			load = time.Since(started)
		}
		mutex.Lock()
		defer mutex.Unlock()
		loads[candidate.Name] = load
	})
	if err != nil {
		return err
	}
	for name, load := range loads {
		monitor.tracker.RecordLoad(name, load, monitor.now())
	}
	return nil
}
