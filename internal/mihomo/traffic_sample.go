package mihomo

// TrafficSample 是最近一秒的流量，两个总量从 mihomo 启动时算起。
type TrafficSample struct {
	Upload        int64 `json:"up"`
	Download      int64 `json:"down"`
	UploadTotal   int64 `json:"upTotal"`
	DownloadTotal int64 `json:"downTotal"`
}
