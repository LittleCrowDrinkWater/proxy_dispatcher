package probe

// Targets 是检测时访问的地址。
type Targets struct {
	// Sites 中应当至少有一个网站直连打不开，排在前面的优先用于快速检测
	Sites []string
	// ExitURL 返回 Cloudflare trace 格式的内容，其中 ip 一行是出口地址
	ExitURL string
	// CountryURL 同样返回 trace 格式的内容，loc 一行是国家或地区。必须是 Claude 自己的地址：
	// 公司网络可能按域名选择线路，其他网站看到的地区与它不同
	CountryURL string
	// DirectSites 直连时总能打开，只用来判断直连本身通不通，不能证明流量经过了代理
	DirectSites []string
	// LoadURL 返回一小段数据，用来比较出口的下载快慢，为空时不比较
	LoadURL string
	// ResolverDomain 的文字记录说明对方按这次 DNS 查询推断出的用户地址
	ResolverDomain string
	// SpeedURLs 各返回至少 5 MB 数据，只在用户手动测网速时访问，前一个拒绝时用后一个
	SpeedURLs []string
}

func DefaultTargets() Targets {
	return Targets{
		Sites: []string{
			"https://www.youtube.com/generate_204",
			"https://x.com/",
			"https://www.google.com/generate_204",
		},
		ExitURL:    "https://www.cloudflare.com/cdn-cgi/trace",
		CountryURL: "https://claude.ai" + tracePath,
		// 国内直连 Cloudflare 时快时慢，其他检测网站又都打不开，只看它们会把正常的直连误判为不通
		DirectSites: []string{"https://www.qq.com/", "https://www.taobao.com/"},
		// 实测 400 KB 足以分辨：快的节点 0.2 秒左右，慢的 1 至 2 秒。再大就太费代理流量
		LoadURL:        "https://speed.cloudflare.com/__down?bytes=400000",
		ResolverDomain: "whoami.ds.akahelp.net",
		// 有的机房地址会被 Cloudflare 拒绝，返回 403
		SpeedURLs: []string{"https://speed.cloudflare.com/__down?bytes=5000000", "https://cachefly.cachefly.net/10mb.test"},
	}
}
