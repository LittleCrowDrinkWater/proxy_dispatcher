package status

// Tun 描述接管全机流量的虚拟网卡。
type Tun struct {
	State TunState `json:"state"`
	// OtherAdapter 是其他程序正开着的虚拟网卡，没有时为空。它不关闭，本程序的 TUN 就不能打开
	OtherAdapter string `json:"other_adapter"`
	// Problem 是最近一次没有打开的原因
	Problem string `json:"problem"`
}
