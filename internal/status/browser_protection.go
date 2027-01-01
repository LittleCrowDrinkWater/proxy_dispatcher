package status

// BrowserProtection 说明浏览器的网页通话功能（WebRTC）会不会绕过代理。
type BrowserProtection string

const (
	BrowserProtectionOff BrowserProtection = "off"
	BrowserProtectionOn  BrowserProtection = "on"
	// BrowserProtectionManaged 表示同一项设置已经由管理员或者其他软件设成了别的内容
	BrowserProtectionManaged     BrowserProtection = "managed"
	BrowserProtectionUnsupported BrowserProtection = "unsupported"
)
