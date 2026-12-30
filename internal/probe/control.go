package probe

import "slices"

// Control 是直连的检测结果，用来判断出口的流量是否真的经过代理。
type Control struct {
	Observation
	// Trusted 为假表示直连流量会经过其他客户端的 TUN，不是真正的直连
	Trusted bool
}

// IsUsable 要求直连本身能联网。否则直连打不开任何网站，每个网站都会被误当成代理有效的证据。
func (control Control) IsUsable() bool {
	return control.Trusted && control.ExitAddress != ""
}

// Proves 表示经出口打开这个网站足以证明流量经过了代理。
func (control Control) Proves(site string) bool {
	return control.IsUsable() && !control.HasOpened(site)
}

// ProofSites 返回能证明代理有效的网站。
func (control Control) ProofSites(sites []string) []string {
	return slices.DeleteFunc(slices.Clone(sites), func(site string) bool { return !control.Proves(site) })
}
