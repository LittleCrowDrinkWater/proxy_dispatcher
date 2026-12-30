package status

// Autostart 说明登录 Windows 时会不会自动启动。
type Autostart struct {
	State AutostartState `json:"state"`
	// Program 是登记的程序，只在登记的是另一份程序或者另一份配置时才有
	Program string `json:"program"`
}
