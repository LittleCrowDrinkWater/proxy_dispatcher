package probe

type Verdict string

const (
	VerdictUnknown Verdict = ""
	VerdictHealthy Verdict = "healthy"
	// VerdictUnstable 表示流量经过了代理，但新建连接经常失败
	VerdictUnstable Verdict = "unstable"
	// VerdictDegraded 表示能连通，但检测网站没有按预期打开
	VerdictDegraded Verdict = "degraded"
	// VerdictNotProxied 表示流量没有经过代理，与直连没有区别
	VerdictNotProxied  Verdict = "not_proxied"
	VerdictUnreachable Verdict = "unreachable"
)
