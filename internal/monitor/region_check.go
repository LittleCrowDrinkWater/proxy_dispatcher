package monitor

import (
	"context"
	"fmt"
	"slices"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/schedule"
)

// needsRegionCheck 在服务正使用直连或没有出口时每轮都查，换了网络才能及时发现；其余时候很少需要。
func (monitor *Monitor) needsRegionCheck() bool {
	isDue := monitor.now().Sub(monitor.region.checkedAt) >= monitor.options.Timing.ScreenInterval
	return slices.ContainsFunc(monitor.services, func(service *serviceState) bool {
		return service.isRegionLimited && service.hasCandidate(outlet.DirectName) && (isDue || service.current == outlet.DirectName || service.current == "")
	})
}

func (monitor *Monitor) checkRegion(ctx context.Context) error {
	const slot = 0
	if err := monitor.core.SelectOutlet(ctx, mihomo.ProbeSlotName(slot), outlet.DirectName); err != nil {
		return fmt.Errorf("prepare probe slot: %w", err)
	}
	country := monitor.inspector.QueryCountry(ctx, monitor.options.SlotPorts[slot])
	// 中途取消时得到的失败结果不可信
	if err := ctx.Err(); err != nil {
		return err
	}
	previous := monitor.region
	monitor.region.record(country, monitor.now())
	if monitor.region.country != previous.country || monitor.region.isUnsupported() != previous.isUnsupported() {
		monitor.logger.Info("checked the region of direct access", "country", monitor.region.country, "failures", monitor.region.failures, "supported", !monitor.region.isUnsupported())
	}
	return nil
}

// permits 确认服务现在可以换到这个出口。只有按地区限制的服务换到直连时才需要查询。
func (monitor *Monitor) permits(ctx context.Context, service *serviceState, name string) (bool, error) {
	if !service.isRegionLimited || name != outlet.DirectName {
		return true, nil
	}
	if err := monitor.checkRegion(ctx); err != nil {
		return false, err
	}
	return monitor.region.isConfirmed(), nil
}

// bestOutlet 返回可以立即换上的最合适的出口，没有时返回空。
func (monitor *Monitor) bestOutlet(ctx context.Context, service *serviceState) (string, error) {
	state := monitor.stateOf(service)
	best := schedule.Best(state)
	isPermitted, err := monitor.permits(ctx, service, best)
	if err != nil || isPermitted {
		return best, err
	}
	state.IsDirectUnsupported = true
	return schedule.Best(state), nil
}
