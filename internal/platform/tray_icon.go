package platform

// TrayIcon 是通知区域里的一个图标。
type TrayIcon struct {
	Tooltip string
	// Images 是一个 ico 文件的内容，显示时按屏幕缩放选用合适的尺寸
	Images []byte
	// OnClick 在用户点击图标时调用，双击只调用一次
	OnClick func()
}
