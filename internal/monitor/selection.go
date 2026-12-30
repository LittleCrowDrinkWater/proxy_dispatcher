package monitor

// Selection 是一个服务选中的出口，保存在磁盘上，重启后恢复。
type Selection struct {
	Outlet string `json:"outlet"`
	// IsPinned 表示由用户手动选定，失效之前不会自动换走
	IsPinned bool `json:"is_pinned"`
}
