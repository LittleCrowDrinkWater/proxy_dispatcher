package monitor

import (
	"context"
	"time"

	"proxy_dispatcher/internal/probe"
)

// Inspector 经检测端口访问检测地址，quickSite 不为空时先只访问它。
type Inspector interface {
	Inspect(ctx context.Context, port int, quickSite string) probe.Observation
	// IsStable 多次访问 sites，判断出口是否时好时坏
	IsStable(ctx context.Context, port int, sites []string) bool
	// IsConnected 判断直连本身通不通
	IsConnected(ctx context.Context, port int) bool
	// MeasureLoad 返回经出口下载一小段数据的用时，没有测出来时返回零
	MeasureLoad(ctx context.Context, port int) time.Duration
	// QueryCountry 返回 Claude 看到的国家或地区代码，查询失败时返回空
	QueryCountry(ctx context.Context, port int) string
}
