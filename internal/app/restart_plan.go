package app

import "proxy_dispatcher/internal/settings"

// restartPlan 是重新开始时使用的内容。
type restartPlan struct {
	// configured 为空表示配置文件没有变
	configured *settings.Settings
	// undo 在新的设置启动不了时恢复原来的文件
	undo func() error
}
