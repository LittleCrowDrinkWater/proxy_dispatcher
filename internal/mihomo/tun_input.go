package mihomo

type TunInput struct {
	// PhysicalAdapter 是直连流量使用的物理网卡，从它的 DHCP 获得直连 DNS
	PhysicalAdapter string
	StrictRoute     bool
}
