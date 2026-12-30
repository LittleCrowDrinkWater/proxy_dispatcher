package monitor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/schedule"
	"proxy_dispatcher/internal/status"
)

// settle 为一个服务做决策并执行。换出口之前先确认新的出口稳定，否则会在几个时好时坏的出口之间来回换。
func (monitor *Monitor) settle(ctx context.Context, service *serviceState) error {
	for attempt := range trialLimit + 1 {
		decision, err := monitor.decide(ctx, service)
		if err != nil {
			return err
		}
		switch decision.Action {
		case schedule.ActionReject:
			return monitor.reject(ctx, service)
		case schedule.ActionSwitch:
			chosen, err := monitor.vet(ctx, service, decision, attempt)
			if err != nil {
				return err
			}
			if chosen != "" {
				decision.Outlet = chosen
				return monitor.switchOutlet(ctx, service, decision)
			}
		default:
			if monitor.tracker.Status(service.current).Failures == 0 {
				service.isReordered = false
			}
			return nil
		}
	}
	return nil
}

// decide 在已知的候选都不可用时，先扩大检测范围，再决策一次。
func (monitor *Monitor) decide(ctx context.Context, service *serviceState) (schedule.Decision, error) {
	decision := schedule.Decide(monitor.stateOf(service))
	if decision.Action == schedule.ActionSearch {
		if err := monitor.search(ctx, service); err != nil {
			return schedule.Decision{}, err
		}
		state := monitor.stateOf(service)
		state.Exhausted = true
		decision = schedule.Decide(state)
		service.futileSearchAt = time.Time{}
		if !state.Accepts(decision.Outlet) {
			service.futileSearchAt = monitor.now()
		}
	}
	return decision, nil
}

// search 先给候选测延迟，再按优先顺序逐批检测，找到一个正常的就停止。
func (monitor *Monitor) search(ctx context.Context, service *serviceState) error {
	timing := monitor.options.Timing
	var unmeasured []outlet.Outlet
	for _, candidate := range schedule.Rank(monitor.stateOf(service)) {
		status := monitor.tracker.Status(candidate.Name)
		needsDelay := status.IsUnresponsive() || status.HasMissed() || status.Samples() == 0
		if needsDelay && monitor.now().Sub(status.ScreenedAt) >= timing.SearchInterval {
			unmeasured = append(unmeasured, candidate.Outlet)
		}
	}
	delays, err := monitor.measure(ctx, unmeasured)
	if err != nil {
		return err
	}
	monitor.recordDelays(unmeasured, delays)

	var jobs []inspectionJob
	for _, candidate := range schedule.Rank(monitor.stateOf(service)) {
		status := monitor.tracker.Status(candidate.Name)
		wasJustChecked := monitor.now().Sub(status.CheckedAt) < timing.Interval
		if !status.IsUnresponsive() && !wasJustChecked && candidate.Kind != outlet.KindDirect && len(jobs) < searchLimit {
			jobs = append(jobs, monitor.newJob(candidate.Outlet))
		}
	}
	for batch := range slices.Chunk(jobs, len(monitor.options.SlotPorts)) {
		if _, err := monitor.inspect(ctx, batch); err != nil {
			return err
		}
		if slices.ContainsFunc(batch, func(job inspectionJob) bool { return monitor.stateOf(service).Accepts(job.target.Name) }) {
			return nil
		}
	}
	return nil
}

func (monitor *Monitor) switchOutlet(ctx context.Context, service *serviceState, decision schedule.Decision) error {
	previous := service.current
	err := monitor.apply(ctx, service, decision.Outlet)
	if errors.Is(err, mihomo.ErrOutletNotFound) {
		monitor.logger.Warn("chosen outlet no longer exists", "service", service.name, "outlet", decision.Outlet)
		return nil
	}
	if err != nil {
		return err
	}
	monitor.logger.Info("switched outlet", "service", service.name, "from", previous, "to", decision.Outlet, "reason", decision.Reason)
	monitor.addEvent(status.Event{Kind: status.EventSwitched, Service: service.name, From: previous, To: decision.Outlet, Reason: string(decision.Reason), EndedPin: service.isPinned})
	service.isPinned = false
	monitor.save(service)
	// 原出口仍然能用时保留旧连接，避免打断下载和通话
	if decision.Reason != schedule.ReasonFailed && decision.Reason != schedule.ReasonRegion && decision.Reason != schedule.ReasonExcluded {
		return nil
	}
	return monitor.closeConnections(ctx, service, decision.Outlet)
}

// apply 让 mihomo 使用指定的出口并更新记录。检测可能被用户操作打断，这一步不能跟着中断，
// 否则 mihomo 已经切换而这里的记录还是旧的。
func (monitor *Monitor) apply(ctx context.Context, service *serviceState, outletName string) error {
	if err := monitor.core.SelectOutlet(context.WithoutCancel(ctx), mihomo.ServiceGroupName(service.name), outletName); err != nil {
		return fmt.Errorf("select outlet for service %q: %w", service.name, err)
	}
	if service.current != outletName {
		service.lastSwitch = monitor.now()
	}
	service.current = outletName
	service.isRejecting = false
	service.isReordered = false
	return nil
}

func (monitor *Monitor) save(service *serviceState) {
	monitor.options.OnSelect(service.name, Selection{Outlet: service.current, IsPinned: service.isPinned})
}

// endPin 解除固定并保存，出口名称仍然保留，重启后可以先用它。
func (monitor *Monitor) endPin(service *serviceState) {
	if service.isPinned {
		service.isPinned = false
		monitor.save(service)
	}
}

func (monitor *Monitor) reject(ctx context.Context, service *serviceState) error {
	if service.isRejecting {
		return nil
	}
	if err := monitor.core.SelectOutlet(context.WithoutCancel(ctx), mihomo.ServiceGroupName(service.name), mihomo.RejectOutlet); err != nil {
		return fmt.Errorf("reject requests of service %q: %w", service.name, err)
	}
	monitor.logger.Error("no outlet works, requests are rejected", "service", service.name, "candidates", len(service.candidates))
	monitor.addEvent(status.Event{Kind: status.EventRejected, Service: service.name, From: service.current, EndedPin: service.isPinned})
	monitor.endPin(service)
	service.current = ""
	service.isRejecting = true
	return monitor.closeConnections(ctx, service, mihomo.RejectOutlet)
}

func (monitor *Monitor) closeConnections(ctx context.Context, service *serviceState, keptOutlet string) error {
	if err := monitor.core.CloseConnections(context.WithoutCancel(ctx), mihomo.ServiceGroupName(service.name), keptOutlet); err != nil {
		return fmt.Errorf("close old connections: %w", err)
	}
	return nil
}
