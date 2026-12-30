package monitor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/schedule"
)

const screenWorkers = 32

// screening 是正在后台进行的一批延迟测量。检测和切换不等它，否则没有响应的节点会耽误好几秒。
type screening struct {
	targets []outlet.Outlet
	delays  []time.Duration
	err     error
	cancel  context.CancelFunc
	done    chan struct{}
}

// startScreening 给到了时间的出口测延迟，没有需要测的时返回空。
func (monitor *Monitor) startScreening(ctx context.Context) *screening {
	targets := monitor.screeningTargets()
	if len(targets) == 0 {
		return nil
	}
	// 总是带上直连，全部没有响应时才能看出是断网
	started := &screening{targets: append(targets, directOutlet), done: make(chan struct{})}
	ctx, started.cancel = context.WithCancel(ctx)
	go func() {
		defer close(started.done)
		started.delays, started.err = monitor.measure(ctx, started.targets)
	}()
	return started
}

// stop 用于一轮检测提前结束，它返回之后才能再次使用 monitor。
func (started *screening) stop() {
	if started != nil {
		started.cancel()
		<-started.done
	}
}

func (monitor *Monitor) finishScreening(started *screening) error {
	if started == nil {
		return nil
	}
	<-started.done
	if started.err != nil {
		return started.err
	}
	monitor.isScreeningForced = false
	hasAnswer := false
	for _, delay := range started.delays {
		hasAnswer = hasAnswer || delay > 0
	}
	// 连直连也没有响应，多半是断网，不能据此给候选排序
	if !hasAnswer {
		return nil
	}
	monitor.recordDelays(started.targets, started.delays)
	monitor.hasDelays = true
	monitor.reportDelays()
	return nil
}

func (monitor *Monitor) screeningTargets() []outlet.Outlet {
	var targets []outlet.Outlet
	seen := map[string]struct{}{outlet.DirectName: {}}
	for _, service := range monitor.services {
		for _, candidate := range service.candidates {
			if _, exists := seen[candidate.Name]; exists {
				continue
			}
			seen[candidate.Name] = struct{}{}
			if monitor.isScreeningForced || monitor.isDelayDue(monitor.tracker.Status(candidate.Name)) {
				targets = append(targets, candidate.Outlet)
			}
		}
	}
	return targets
}

// isDelayDue 在结果还不够多、或者刚刚没有响应时缩短间隔，对一直没有响应的放慢。
func (monitor *Monitor) isDelayDue(status schedule.Status) bool {
	timing := monitor.options.Timing
	interval := timing.SampleInterval
	switch {
	case status.Samples() < schedule.SampleLimit:
		interval = timing.Interval / 2
	case status.HasMissed() || monitor.isOffline:
		interval = timing.SearchInterval
	case status.IsUnresponsive():
		interval = timing.ScreenInterval
	}
	return monitor.now().Sub(status.ScreenedAt) >= interval
}

func (monitor *Monitor) recordDelays(targets []outlet.Outlet, delays []time.Duration) {
	now := monitor.now()
	for i, target := range targets {
		monitor.tracker.RecordDelay(target.Name, delays[i], now)
	}
}

func (monitor *Monitor) reportDelays() {
	if monitor.now().Sub(monitor.reportedAt) < monitor.options.Timing.ScreenInterval {
		return
	}
	monitor.reportedAt = monitor.now()
	total, responsive := 0, 0
	for _, registered := range monitor.registry.All() {
		status := monitor.tracker.Status(registered.Name)
		if status.ScreenedAt.IsZero() {
			continue
		}
		total++
		if !status.IsUnresponsive() {
			responsive++
		}
	}
	monitor.logger.Info("measured outlets", "total", total, "responsive", responsive)
}

func (monitor *Monitor) measure(ctx context.Context, targets []outlet.Outlet) ([]time.Duration, error) {
	var (
		group    sync.WaitGroup
		mutex    sync.Mutex
		problems []error
		delays   = make([]time.Duration, len(targets))
		queue    = make(chan int, len(targets))
	)
	for i := range targets {
		queue <- i
	}
	close(queue)
	for range min(screenWorkers, len(targets)) {
		group.Go(func() {
			for i := range queue {
				delay, err := monitor.core.MeasureDelay(ctx, targets[i], monitor.options.ScreenURL, monitor.options.Timing.ScreenTimeout)
				if err != nil {
					mutex.Lock()
					problems = append(problems, fmt.Errorf("measure outlet delay: %w", err))
					mutex.Unlock()
					return
				}
				delays[i] = delay
			}
		})
	}
	group.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return delays, errors.Join(problems...)
}
