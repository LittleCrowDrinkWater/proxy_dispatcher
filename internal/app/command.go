package app

import (
	"context"
	"time"

	"proxy_dispatcher/internal/status"
)

const commandTimeout = 20 * time.Second

// command 是来自界面的操作，在主循环里执行，因为 monitor 不能并发使用。
type command struct {
	action  func(ctx context.Context) error
	timeout time.Duration
	result  chan error
}

func (dispatcher *Dispatcher) SelectOutlet(ctx context.Context, service, outletName string) error {
	return dispatcher.execute(ctx, func(ctx context.Context) error { return dispatcher.monitor.Pin(ctx, service, outletName) })
}

func (dispatcher *Dispatcher) ReleaseOutlet(ctx context.Context, service string) error {
	return dispatcher.execute(ctx, func(ctx context.Context) error { return dispatcher.monitor.Release(ctx, service) })
}

// SetSourceOrder 先保存再应用，否则重启后会变回原来的顺序。
func (dispatcher *Dispatcher) SetSourceOrder(ctx context.Context, order []string) error {
	return dispatcher.execute(ctx, func(context.Context) error {
		if !dispatcher.sourceOrder.accepts(order) {
			return status.ErrSourcesChanged
		}
		if err := dispatcher.sourceOrder.save(order); err != nil {
			return err
		}
		dispatcher.monitor.ReorderSources(order)
		return nil
	})
}

// CheckNow 立即重新检测全部出口，不等检测结束就返回。
func (dispatcher *Dispatcher) CheckNow(ctx context.Context) error {
	return dispatcher.execute(ctx, func(context.Context) error {
		dispatcher.monitor.CheckEverything()
		return nil
	})
}

func (dispatcher *Dispatcher) execute(ctx context.Context, action func(ctx context.Context) error) error {
	return dispatcher.executeWithin(ctx, commandTimeout, action)
}

func (dispatcher *Dispatcher) executeWithin(ctx context.Context, timeout time.Duration, action func(ctx context.Context) error) error {
	if !dispatcher.isReady() {
		return status.ErrNotReady
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dispatcher.waiting.Add(1)
	// 一轮检测可能要十几秒，中断它可以让操作马上生效
	select {
	case dispatcher.interrupts <- struct{}{}:
	default:
	}
	requested := command{action: action, timeout: timeout, result: make(chan error, 1)}
	select {
	case dispatcher.commands <- requested:
		dispatcher.waiting.Add(-1)
	case <-ctx.Done():
		dispatcher.waiting.Add(-1)
		return status.ErrNotReady
	}
	return <-requested.result
}

func (dispatcher *Dispatcher) runCommand(ctx context.Context, requested command) {
	select {
	case <-dispatcher.interrupts:
	default:
	}
	ctx, cancel := context.WithTimeout(ctx, requested.timeout)
	defer cancel()
	requested.result <- requested.action(ctx)
}
