package source

// Contribution 是一个来源需要写入 mihomo 配置的内容。
type Contribution struct {
	Proxies         []map[string]any
	Provider        map[string]any
	BypassProcesses []string
	Warnings        []string
}
