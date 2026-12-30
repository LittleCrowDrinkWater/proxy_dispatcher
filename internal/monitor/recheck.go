package monitor

import (
	"context"
	"slices"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/schedule"
)

// recheckFailed 在当前出口第一次失败后马上复查，不等下一轮。同时检查准备换上的出口，确认失效后就能直接换；
// 还要带上直连对照，否则断网会被当成出口失效。返回假表示整个网络都不通。
func (monitor *Monitor) recheckFailed(ctx context.Context, previous map[string]schedule.Status, startedAt time.Time) (bool, error) {
	// 第一次检测如果是等到超时才失败，已经不是短暂的抖动，不用再等
	pause := max(0, monitor.options.Timing.RecheckDelay-monitor.now().Sub(startedAt))
	direct := inspectionJob{target: directOutlet}
	hasFailed := false
	var trials, others, failed []inspectionJob
	add := func(jobs []inspectionJob, added ...inspectionJob) []inspectionJob {
		for _, job := range added {
			if !slices.ContainsFunc(jobs, func(existing inspectionJob) bool { return existing.target.Name == job.target.Name }) {
				jobs = append(jobs, job)
			}
		}
		return jobs
	}
	for _, service := range monitor.services {
		index := slices.IndexFunc(service.candidates, func(candidate outlet.Candidate) bool { return candidate.Name == service.current })
		// 还没有出口，或者正在离开用户刚排除的出口
		if index < 0 {
			continue
		}
		recheck := inspectionJob{target: service.candidates[index].Outlet}
		if monitor.tracker.Status(service.current).Failures != 1 {
			// 只有它们也不通，才能说明是断网
			others = add(others, recheck)
			continue
		}
		hasFailed = true
		recheck.pause = pause
		recheck.isStrict = recheck.target.Kind != outlet.KindDirect
		if service.current == outlet.DirectName {
			direct.pause = pause
		} else {
			failed = add(failed, recheck)
		}
		trials = add(trials, monitor.trialJobs(monitor.trials(service, "", trialSize))...)
	}
	if !hasFailed {
		return true, nil
	}
	isOnline, err := monitor.inspect(ctx, slices.Concat(add([]inspectionJob{direct}, slices.Concat(trials, others)...), failed))
	if err != nil {
		return false, err
	}
	if !isOnline {
		for name, status := range previous {
			monitor.tracker.Restore(name, status)
		}
		return false, nil
	}
	monitor.confirmCoverage(trials)
	return true, nil
}

func (monitor *Monitor) currentStatuses() map[string]schedule.Status {
	statuses := make(map[string]schedule.Status)
	for _, service := range monitor.services {
		if service.current != "" {
			statuses[service.current] = monitor.tracker.Status(service.current)
		}
	}
	return statuses
}
