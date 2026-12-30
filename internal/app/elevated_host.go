package app

import "context"

// elevatedHost 以管理员权限运行 mihomo，创建虚拟网卡需要这个权限。
type elevatedHost interface {
	IsSupported() bool
	// IsUsable 表示不需要再次授权就能启动
	IsUsable() bool
	// Ensure 在需要时请用户授权并安装
	Ensure(ctx context.Context) error
	Launch(ctx context.Context) error
}
