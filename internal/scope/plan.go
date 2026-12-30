package scope

import "proxy_dispatcher/internal/settings"

// Plan 是一个服务实际使用的设置，由配置文件和用户在页面上的调整合成。
type Plan struct {
	Policy      settings.Policy
	Sensitivity settings.Sensitivity
	Selection   Selection
}
