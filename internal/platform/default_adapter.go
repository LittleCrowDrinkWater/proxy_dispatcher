package platform

// DefaultAdapter 是访问互联网时系统选用的网卡。
type DefaultAdapter struct {
	Name string
	// IsVirtual 表示它是其他程序创建的虚拟网卡，通常说明有别的 TUN 正开着
	IsVirtual bool
}
