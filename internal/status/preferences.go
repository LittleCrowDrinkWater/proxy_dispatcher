package status

import "proxy_dispatcher/internal/settings"

// Preferences 是设置页需要的内容。
type Preferences struct {
	Values settings.Preferences `json:"values"`
	// Configured 是配置文件里的值，没有配置文件时是默认值
	Configured settings.Preferences `json:"configured"`
	HasFile    bool                 `json:"has_file"`
	// Adapters 是现在能连接其他网络的网卡
	Adapters []string `json:"adapters"`
	// Failure 不为空时，说明保存过的设置为什么没有使用
	Failure string `json:"failure"`
}
