package source

import "log/slog"

type Options struct {
	Logger *slog.Logger
	// DataDir 是 mihomo 的工作目录
	DataDir string
	// ReadOnly 为真时不启动其他客户端，也不改动它们的设置
	ReadOnly bool
	// DirectIsBound 为真时直连流量指定了物理网卡，其他客户端的 TUN 截不到它
	DirectIsBound bool
}
