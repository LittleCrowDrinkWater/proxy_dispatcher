package app

// autostartEntry 是登录时自动启动的登记，测试时换成不影响系统的实现。
type autostartEntry interface {
	Arguments() ([]string, error)
	Set(arguments []string) error
	Remove() error
}
