package status

// DNSRoute 说明国外网站的域名在哪里查询。
type DNSRoute string

const (
	// DNSAtNode 表示本机不查询，由节点查询
	DNSAtNode DNSRoute = "node"
	// DNSViaProxy 表示本机经过代理查询
	DNSViaProxy DNSRoute = "proxy"
	// DNSDirect 表示本机直接查询，DNS 服务商能看到用户的 IP 和查询的域名
	DNSDirect DNSRoute = "direct"
)
