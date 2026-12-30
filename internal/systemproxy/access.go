package systemproxy

// Access 读写操作系统的代理设置。
type Access interface {
	Read() (Settings, error)
	Write(settings Settings) error
}
