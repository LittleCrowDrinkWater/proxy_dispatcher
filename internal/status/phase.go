package status

type Phase string

const (
	// PhaseStarting 表示正在读取来源或启动 mihomo，代理还不能使用
	PhaseStarting Phase = "starting"
	// PhaseChecking 表示代理已经可以使用，首轮检测还没有完成
	PhaseChecking Phase = "checking"
	PhaseRunning  Phase = "running"
)
