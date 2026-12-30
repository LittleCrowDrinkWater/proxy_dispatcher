package mihomo

// TunAdapterName 是开启 TUN 时创建的虚拟网卡。
const TunAdapterName = "proxy_dispatcher"

// 这些域名要返回真实地址：局域网设备、Windows 判断是否联网，以及对时和语音通话使用的协议
var realAddressDomains = []string{
	"*", "+.lan", "+.local", "+.localdomain", "+.home.arpa",
	"+.msftconnecttest.com", "+.msftncsi.com",
	"time.*.com", "time.*.gov", "ntp.*.com", "+.pool.ntp.org", "+.stun.*.*", "+.stun.*.*.*",
}

// addTun 让 mihomo 接管全机流量。
//
// DNS 查询得到的是虚构地址，mihomo 由此知道连接要去的域名，再按规则转发。不能返回真实地址：
// 被污染的域名会得到错误的结果。程序自己加密查询 DNS 时，改从连接的内容里识别域名。
func addTun(config map[string]any, input ConfigInput) {
	config["tun"] = map[string]any{
		"enable": true,
		"device": TunAdapterName,
		// 不使用系统的协议栈，它要求 Windows 防火墙放行入站连接
		"stack":                 "gvisor",
		"auto-route":            true,
		"auto-detect-interface": input.InterfaceName == "",
		"strict-route":          input.Tun.StrictRoute,
		"dns-hijack":            []string{"any:53", "tcp://any:53"},
	}
	dns := map[string]any{
		"enable":         true,
		"ipv6":           false,
		"enhanced-mode":  "fake-ip",
		"fake-ip-range":  "198.18.0.1/16",
		"fake-ip-filter": realAddressDomains,
		"nameserver":     []string{"dhcp://" + input.Tun.PhysicalAdapter},
	}
	if len(input.DirectDNS) > 0 {
		dns["default-nameserver"] = input.DirectDNS
		dns["nameserver"] = input.DirectDNS
	}
	config["dns"] = dns
	config["sniffer"] = map[string]any{
		"enable":               true,
		"parse-pure-ip":        true,
		"override-destination": false,
		"sniff": map[string]any{
			"HTTP": map[string]any{"ports": []int{80}},
			"TLS":  map[string]any{"ports": []int{443}},
			"QUIC": map[string]any{"ports": []int{443}},
		},
	}
	// 其他程序会记住虚构地址，内核重新启动后仍要认得它们
	config["profile"] = map[string]any{"store-selected": true, "store-fake-ip": true}
}
