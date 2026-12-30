package launcher

type State string

const (
	StateRunning State = "running"
	StateMissing State = "missing"
	// StateStarted 表示刚刚启动了它，还需要一段时间才能使用
	StateStarted State = "started"
)
