package monitor

import (
	"context"
	"sync"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/probe"
)

// inspect 检测并记录一批出口。返回假表示整个网络都不通，此时不记录结果，否则断网会被当成所有出口失效。
func (monitor *Monitor) inspect(ctx context.Context, jobs []inspectionJob) (bool, error) {
	observations, err := monitor.observe(ctx, jobs)
	if err != nil {
		return false, err
	}
	control := monitor.history.Current()
	if direct, included := observations[outlet.DirectName]; included && direct.Complete {
		if isUnreachable(observations) {
			return false, nil
		}
		monitor.history.Add(direct, monitor.options.ControlIsTrusted())
		control = monitor.history.Current()
		if err := monitor.repeatOutdated(ctx, jobs, observations, control); err != nil {
			return false, err
		}
	}
	now := monitor.now()
	for _, job := range jobs {
		if observation, exists := observations[job.target.Name]; exists {
			verdict := monitor.judge(job.target, observation, control)
			// 已知打不开的网站总是等到超时，不能说明出口慢
			if observation.Duration > 0 && !job.isRecheck {
				monitor.tracker.RecordResponse(job.target.Name, observation.Duration, now)
			}
			monitor.record(job.target, verdict, now)
			if job.isStrict && job.quickSite == "" && verdict == probe.VerdictHealthy {
				monitor.tracker.RecordConfirmation(job.target.Name, now)
			}
			// 没有走代理等整体性的问题，不能算成打不开个别网站
			if verdict == probe.VerdictHealthy || verdict == probe.VerdictUnstable {
				monitor.coverage.record(job.target.Name, observation, monitor.options.Sites, now)
			}
			monitor.tracker.RecordPartial(job.target.Name, monitor.coverage.isMissing(job.target.Name, missingThreshold, now))
		}
	}
	return true, nil
}

func isUnreachable(observations map[string]probe.Observation) bool {
	for _, observation := range observations {
		if observation.IsReachable() {
			return false
		}
	}
	return true
}

// repeatOutdated 重新完整检测那些快速检测依据已经失效的出口：直连现在也能打开同一个网站了。
func (monitor *Monitor) repeatOutdated(ctx context.Context, jobs []inspectionJob, observations map[string]probe.Observation, control probe.Control) error {
	var outdated []inspectionJob
	for _, job := range jobs {
		observation, exists := observations[job.target.Name]
		if exists && job.target.Kind != outlet.KindDirect && !observation.Complete && !control.Proves(job.quickSite) {
			outdated = append(outdated, inspectionJob{target: job.target, isStrict: job.isStrict})
		}
	}
	if len(outdated) == 0 {
		return nil
	}
	repeated, err := monitor.observe(ctx, outdated)
	for name, observation := range repeated {
		observations[name] = observation
	}
	return err
}

func (monitor *Monitor) judge(target outlet.Outlet, observation probe.Observation, control probe.Control) probe.Verdict {
	switch {
	case target.Kind == outlet.KindDirect && observation.IsReachable():
		return probe.VerdictHealthy
	case target.Kind == outlet.KindDirect:
		return probe.VerdictUnreachable
	case !observation.Complete && observation.IsUnstable:
		return probe.VerdictUnstable
	case !observation.Complete:
		return probe.VerdictHealthy
	default:
		return probe.Judge(observation, control, monitor.options.Sites)
	}
}

// examineFurther 补充一次检测说明不了的情况。
func (monitor *Monitor) examineFurther(ctx context.Context, port int, job inspectionJob, observation *probe.Observation) {
	if job.target.Kind == outlet.KindDirect && !observation.IsReachable() {
		observation.IsConnected = monitor.inspector.IsConnected(ctx, port)
	}
	if job.needsStabilityCheck(*observation) {
		observation.IsUnstable = !monitor.inspector.IsStable(ctx, port, observation.Opened)
	}
}

func (monitor *Monitor) record(target outlet.Outlet, verdict probe.Verdict, now time.Time) {
	previous := monitor.tracker.Status(target.Name).Verdict
	monitor.tracker.RecordVerdict(target.Name, verdict, now)
	if verdict == previous {
		return
	}
	for _, service := range monitor.services {
		if service.current == target.Name {
			monitor.logger.Info("outlet status changed", "service", service.name, "outlet", target.Name, "status", verdict)
		}
	}
}

// observe 用全部检测槽位并行检测。某个出口刚从 mihomo 中消失时，结果里没有它。
func (monitor *Monitor) observe(ctx context.Context, jobs []inspectionJob) (map[string]probe.Observation, error) {
	var mutex sync.Mutex
	observations := make(map[string]probe.Observation, len(jobs))
	err := useSlots(ctx, monitor, jobs, func(job inspectionJob) string { return job.target.Name }, func(port int, job inspectionJob) {
		if monitor.wait(ctx, job.pause) != nil {
			return
		}
		observation := monitor.inspector.Inspect(ctx, port, job.quickSite)
		monitor.examineFurther(ctx, port, job, &observation)
		mutex.Lock()
		defer mutex.Unlock()
		observations[job.target.Name] = observation
	})
	if err != nil {
		return nil, err
	}
	return observations, nil
}
