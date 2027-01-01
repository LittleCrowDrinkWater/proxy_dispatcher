package mihomo

// TunAdapterName 是开启 TUN 时创建的虚拟网卡。
const TunAdapterName = "proxy_dispatcher"

// addTun 让 mihomo 接管全机流量。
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
