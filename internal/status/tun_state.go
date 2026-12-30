package status

type TunState string

const (
	TunOff TunState = "off"
	TunOn  TunState = "on"
	// TunStarting 表示正在启动带 TUN 的内核，包括它意外退出之后
	TunStarting TunState = "starting"
	// TunWaiting 表示用户要求打开，但其他程序的虚拟网卡还开着，或者还没有连上网络
	TunWaiting TunState = "waiting"
	// TunFailed 表示没有打开成功，已经改用普通方式运行
	TunFailed TunState = "failed"
	// TunUnavailable 表示当前系统不支持
	TunUnavailable TunState = "unavailable"
)
