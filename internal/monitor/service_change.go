package monitor

import (
	"context"
	"fmt"
	"slices"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/schedule"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

// Configure 改变服务的切换策略和候选。正在使用的出口仍然在候选里时不换，否则立即换走，手动固定的也一样。
func (monitor *Monitor) Configure(ctx context.Context, serviceName string, plan scope.Plan) error {
	service, err := monitor.findService(serviceName)
	if err != nil {
		return err
	}
	monitor.Prepare(serviceName, plan)
	monitor.logger.Info("changed the settings of a service", "service", service.name, "policy", plan.Policy, "sensitivity", plan.Sensitivity, "candidates", len(service.candidates))
	if service.current != "" && !service.hasCandidate(service.current) {
		if err := monitor.leaveExcluded(ctx, service); err != nil {
			return err
		}
	}
	monitor.publish(0)
	return nil
}

// Prepare 只更新设置，不切换出口，用于启动时恢复用户的设置。
func (monitor *Monitor) Prepare(serviceName string, plan scope.Plan) {
	service, err := monitor.findService(serviceName)
	if err != nil {
		return
	}
	service.policy, service.sensitivity = plan.Policy, plan.Sensitivity
	service.selectors, service.manualSelectors = plan.Selection.Automatic, plan.Selection.Manual
	service.candidates = monitor.candidatesOf(service)
	// 之前没有搜到合适的出口，不代表新的候选里也没有
	service.futileSearchAt = time.Time{}
	// 有从来没有测过延迟的候选时，下一轮先测完再选，否则会按列表里的先后换到很慢的节点
	if slices.ContainsFunc(service.candidates, func(candidate outlet.Candidate) bool {
		return monitor.tracker.Status(candidate.Name).ScreenedAt.IsZero()
	}) {
		monitor.hasDelays = false
	}
}

// leaveExcluded 换到已经检测过的出口。还没有合适的就留给下一轮去找，期间继续用原来的，免得断网；
// 直连除外：用户不想暴露自己的地址，所以先拒绝请求。
func (monitor *Monitor) leaveExcluded(ctx context.Context, service *serviceState) error {
	best, err := monitor.bestOutlet(ctx, service)
	if err != nil {
		return err
	}
	if best != "" {
		return monitor.switchOutlet(ctx, service, schedule.Decision{Action: schedule.ActionSwitch, Outlet: best, Reason: schedule.ReasonExcluded})
	}
	if service.current == outlet.DirectName {
		return monitor.reject(ctx, service)
	}
	return nil
}

// AddService 开始管理一个新的服务，它的策略组必须已经在 mihomo 的配置里。
func (monitor *Monitor) AddService(ctx context.Context, added settings.ServiceSettings, plan scope.Plan) error {
	service := newServiceState(added)
	monitor.services = append(monitor.services, service)
	monitor.Prepare(added.Name, plan)
	best, err := monitor.bestOutlet(ctx, service)
	if err != nil {
		return err
	}
	if best != "" {
		if err := monitor.switchOutlet(ctx, service, schedule.Decision{Action: schedule.ActionSwitch, Outlet: best, Reason: schedule.ReasonNoOutlet}); err != nil {
			return err
		}
	} else if err := monitor.core.SelectOutlet(ctx, mihomo.ServiceGroupName(service.name), mihomo.RejectOutlet); err != nil {
		// mihomo 会沿用同名服务以前的选择，那个出口现在不一定还能用
		return err
	}
	monitor.publish(0)
	return nil
}

// Suspend 在服务改名或删除之前调用。mihomo 按名称记住选择，不先改成拒绝的话，以后再用这个名称的服务
// 会从旧的出口开始，那可能是没有检查过地区的直连。
func (monitor *Monitor) Suspend(ctx context.Context, name string) error {
	service, err := monitor.findService(name)
	if err != nil {
		return err
	}
	if err := monitor.core.SelectOutlet(ctx, mihomo.ServiceGroupName(service.name), mihomo.RejectOutlet); err != nil {
		return fmt.Errorf("suspend service %q: %w", service.name, err)
	}
	return nil
}

// RenameService 让服务改用新的名称，继续使用原来的出口，它的策略组必须已经在 mihomo 的配置里。
// 旧连接属于已经不存在的策略组，以后换出口时管不到它们，所以关闭。
func (monitor *Monitor) RenameService(ctx context.Context, name, renamed string) error {
	service, err := monitor.findService(name)
	if err != nil {
		return err
	}
	previous := *service
	service.name = renamed
	if service.current != "" {
		monitor.save(service)
	}
	if err := monitor.Reapply(ctx); err != nil {
		return err
	}
	monitor.publish(0)
	return monitor.closeConnections(ctx, &previous, "")
}

// RemoveService 不再管理一个服务，并关闭它的连接，让程序按剩下的规则重新连接。
func (monitor *Monitor) RemoveService(ctx context.Context, name string) error {
	service, err := monitor.findService(name)
	if err != nil {
		return err
	}
	monitor.services = slices.DeleteFunc(monitor.services, func(existing *serviceState) bool { return existing == service })
	monitor.publish(0)
	return monitor.closeConnections(ctx, service, "")
}

func newServiceState(service settings.ServiceSettings) *serviceState {
	return &serviceState{
		name:            service.Name,
		domains:         service.Domains(),
		isDefault:       service.IsDefault(),
		isRegionLimited: slices.ContainsFunc(service.Domains(), probe.IsRegionLimited),
		policy:          service.Policy,
		sensitivity:     settings.SensitivityStandard,
	}
}

func (monitor *Monitor) candidatesOf(service *serviceState) []outlet.Candidate {
	return monitor.registry.Candidates(arrange(service.selectors, monitor.options.SourceOrder), service.manualSelectors)
}

// recordDisappeared 更新已经不在节点列表里的出口，mihomo 发现它不存在时会自动改为拒绝。
func (monitor *Monitor) recordDisappeared(service *serviceState) {
	monitor.logger.Warn("selected outlet disappeared", "service", service.name, "outlet", service.current)
	monitor.addEvent(status.Event{Kind: status.EventDisappeared, Service: service.name, From: service.current, EndedPin: service.isPinned})
	monitor.endPin(service)
	service.current = ""
}
