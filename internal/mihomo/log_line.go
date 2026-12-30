package mihomo

import "strings"

type LogLine struct {
	Level string `json:"type"`
	Text  string `json:"payload"`
}

// FailedService 返回这条连接失败的日志属于哪个服务，不是连接失败时返回空。
func (line LogLine) FailedService() string {
	// 例如 [TCP] dial service_global (match Match/) 127.0.0.1:1 --> example.com:443 error: ...
	_, failed, isDial := strings.Cut(line.Text, "] dial ")
	if !isDial || line.Level != "warning" {
		return ""
	}
	group, _, _ := strings.Cut(failed, " (match ")
	return serviceOfGroup(group)
}

// IsProbe 表示这行日志由检测请求产生。
func (line LogLine) IsProbe() bool {
	return strings.Contains(line.Text, probeSlotPrefix)
}
