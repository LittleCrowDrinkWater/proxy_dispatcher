package updater

import "time"

// patience 是更新进程在每一步最多等多久。
type patience struct {
	// exit 是等程序自己退出的时间，它要恢复系统代理并关闭 TUN
	exit  time.Duration
	start time.Duration
	// steady 是没有读到节点时的观察时间，例如端口被占用。页面一直能打开就说明程序没有问题
	steady time.Duration
}

var usualPatience = patience{exit: time.Minute, start: 90 * time.Second, steady: 15 * time.Second}
