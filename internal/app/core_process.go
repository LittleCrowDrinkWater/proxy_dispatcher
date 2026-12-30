package app

import "time"

// coreProcess 是正在运行的 mihomo。开启 TUN 时它运行在提权的宿主进程里，其余时候由本程序直接启动。
type coreProcess interface {
	Done() <-chan struct{}
	ExitError() error
	Stop(grace time.Duration)
}
