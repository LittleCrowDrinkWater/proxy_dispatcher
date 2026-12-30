package status

// SiteResult 是经代理入口访问一个网站的结果。
type SiteResult struct {
	Address string `json:"address"`
	// StatusCode 为零表示没有收到应答，原因见 IsTimeout
	StatusCode           int   `json:"status_code"`
	IsTimeout            bool  `json:"is_timeout"`
	DurationMilliseconds int64 `json:"duration_milliseconds"`
	// Region 是网站看到的国家或地区代码，只有提供查询地址的网站才有
	Region string `json:"region"`
	// Route 在没有收到应答时为空
	Route
}
