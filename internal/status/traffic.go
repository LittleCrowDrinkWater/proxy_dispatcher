package status

// Traffic 是经过代理入口和检测端口的流量。
type Traffic struct {
	// Samples 每秒一个，从旧到新排列，只保留最近几分钟
	Samples []TrafficSample `json:"samples"`
	// 两个总量从 mihomo 启动时算起
	UploadTotal   int64 `json:"upload_total"`
	DownloadTotal int64 `json:"download_total"`
}
