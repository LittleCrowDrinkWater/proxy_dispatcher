package monitor

import (
	"context"
	"time"

	"proxy_dispatcher/internal/outlet"
)

// Core 是调度时用到的 mihomo 控制接口。
type Core interface {
	SelectOutlet(ctx context.Context, group, outletName string) error
	// MeasureDelay 在出口没有响应时返回零，不返回错误
	MeasureDelay(ctx context.Context, target outlet.Outlet, address string, timeout time.Duration) (time.Duration, error)
	// CloseConnections 关闭策略组中没有使用 keptOutlet 的连接
	CloseConnections(ctx context.Context, group, keptOutlet string) error
}
