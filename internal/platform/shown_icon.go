package platform

// ShownIcon 是正在显示的托盘图标。
type ShownIcon interface {
	// Notify 弹出系统通知，点击通知和点击图标的作用相同。过长的内容会被截断
	Notify(title, text string)
	// Remove 移除图标，之后不能再使用
	Remove()
}
