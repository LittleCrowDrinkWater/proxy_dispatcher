package status

// Release 是 GitHub 上最新的发布版本。
type Release struct {
	Version string `json:"version"`
	IsNewer bool   `json:"is_newer"`
	// Address 是说明这个版本的网页
	Address string `json:"address"`
}
