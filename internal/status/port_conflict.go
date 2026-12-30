package status

// PortConflict 是配置要用、但是打不开的端口。
type PortConflict struct {
	Port int `json:"port"`
	// Program 是占用它的程序，查不到时为空，例如端口被 Windows 保留
	Program string `json:"program"`
}
