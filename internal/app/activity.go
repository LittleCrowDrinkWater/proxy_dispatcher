package app

import (
	"context"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/status"
)

const reconnectDelay = time.Second

// recordActivity 在后台记录速度和 mihomo 的日志，直到 ctx 被取消。
func (dispatcher *Dispatcher) recordActivity(ctx context.Context) {
	go keepWatching(ctx, func() error {
		return dispatcher.controller.WatchTraffic(ctx, func(sample mihomo.TrafficSample) {
			recorded := status.TrafficSample{At: time.Now(), Upload: sample.Upload, Download: sample.Download}
			dispatcher.traffic.Add(recorded, sample.UploadTotal, sample.DownloadTotal)
		})
	})
	go keepWatching(ctx, func() error {
		return dispatcher.controller.WatchLogs(ctx, func(line mihomo.LogLine) {
			// 检测每轮都会产生几行，混在一起就看不清用户自己的连接
			if line.IsProbe() {
				return
			}
			dispatcher.logs.Add(status.LogFromCore, coreLogLevel(line.Level), line.Text)
			if service := line.FailedService(); service != "" {
				dispatcher.suspect(service)
			}
		})
	})
	go dispatcher.watchStalledConnections(ctx)
}

// keepWatching 在连接断开后重连，mihomo 重新启动时会断开。
func keepWatching(ctx context.Context, watch func() error) {
	for {
		_ = watch()
		if sleep(ctx, reconnectDelay) != nil {
			return
		}
	}
}

func coreLogLevel(level string) status.LogLevel {
	switch level {
	case "error":
		return status.LogError
	case "warning":
		return status.LogWarning
	default:
		return status.LogInfo
	}
}

func (dispatcher *Dispatcher) Traffic() status.Traffic {
	return dispatcher.traffic.Traffic()
}

// Logs 返回序号大于 after 的日志。
func (dispatcher *Dispatcher) Logs(after int64) []status.LogEntry {
	return dispatcher.logs.After(after)
}
