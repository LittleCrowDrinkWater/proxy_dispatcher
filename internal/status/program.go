package status

// Program 是设置页上关于程序自己的内容。
type Program struct {
	Version string `json:"version"`
	// IsUpdatable 为假表示这是自行编译的版本，不能从 GitHub 更新
	IsUpdatable bool      `json:"is_updatable"`
	Update      Update    `json:"update"`
	Autostart   Autostart `json:"autostart"`
}
