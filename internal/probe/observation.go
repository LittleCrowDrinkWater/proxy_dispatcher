package probe

import (
	"slices"
	"time"
)

// Observation 是经某个出口访问检测地址得到的结果。
type Observation struct {
	Opened      []string
	ExitAddress string
	// Complete 为假表示快速检测已经成功，没有继续访问其余地址
	Complete bool
	// IsUnstable 表示能够打开网站，但多次访问时经常失败
	IsUnstable bool
	// IsConnected 只用于直连，表示检测地址都打不开，但网络是通的
	IsConnected bool
	// Duration 是快速检测打开网站的用时，没有打开时按超时计算，没有做快速检测时为零
	Duration time.Duration
}

func (observation Observation) IsReachable() bool {
	return len(observation.Opened) > 0 || observation.ExitAddress != "" || observation.IsConnected
}

func (observation Observation) HasOpened(site string) bool {
	return slices.Contains(observation.Opened, site)
}
