package monitor

import (
	"context"
	"errors"
	"slices"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/status"
)

// Pin 让服务固定使用指定的出口，直到它失效或者用户恢复自动。只能选择服务配置里允许的出口。
func (monitor *Monitor) Pin(ctx context.Context, serviceName, outletName string) error {
	service, err := monitor.findService(serviceName)
	if err != nil {
		return err
	}
	if !service.hasCandidate(outletName) {
		return status.ErrOutletNotAllowed
	}
	// 查询失败时仍然尊重用户的选择，下一轮会再查
	if _, err := monitor.permits(ctx, service, outletName); err != nil {
		return err
	}
	if outletName == outlet.DirectName && monitor.stateOf(service).IsDirectUnsupported {
		return status.ErrRegionUnsupported
	}
	previous := service.current
	if err := monitor.apply(ctx, service, outletName); err != nil {
		if errors.Is(err, mihomo.ErrOutletNotFound) {
			return status.ErrOutletNotAllowed
		}
		return err
	}
	service.isPinned = true
	// 之前累计的失败次数会让它在下一轮就被换掉，用户选定后要重新检测
	monitor.tracker.ForgetFailures(outletName)
	monitor.logger.Info("pinned outlet", "service", service.name, "from", previous, "to", outletName)
	monitor.finishManualChange(ctx, service, status.Event{Kind: status.EventPinned, Service: service.name, From: previous, To: outletName})
	return nil
}

// Release 取消固定，并立即换到按策略最合适的出口，不等下一次切换条件满足。
func (monitor *Monitor) Release(ctx context.Context, serviceName string) error {
	service, err := monitor.findService(serviceName)
	if err != nil || !service.isPinned {
		return err
	}
	previous := service.current
	best, err := monitor.bestOutlet(ctx, service)
	if err != nil {
		return err
	}
	if best != "" {
		if err := monitor.apply(ctx, service, best); err != nil && !errors.Is(err, mihomo.ErrOutletNotFound) {
			return err
		}
	}
	service.isPinned = false
	monitor.logger.Info("released outlet", "service", service.name, "from", previous, "to", service.current)
	monitor.finishManualChange(ctx, service, status.Event{Kind: status.EventReleased, Service: service.name, From: previous, To: service.current})
	return nil
}

func (monitor *Monitor) finishManualChange(ctx context.Context, service *serviceState, event status.Event) {
	monitor.addEvent(event)
	monitor.save(service)
	monitor.publish(0)
	if event.From == event.To {
		return
	}
	// 用户希望马上换过去，而浏览器会长时间复用旧连接
	if err := monitor.closeConnections(ctx, service, service.current); err != nil {
		monitor.logger.Warn("old connections keep using the previous outlet", "service", service.name, "error", err)
	}
}

func (monitor *Monitor) findService(name string) (*serviceState, error) {
	index := slices.IndexFunc(monitor.services, func(service *serviceState) bool { return service.name == name })
	if index < 0 {
		return nil, status.ErrUnknownService
	}
	return monitor.services[index], nil
}
