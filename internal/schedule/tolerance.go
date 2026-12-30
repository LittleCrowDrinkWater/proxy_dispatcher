package schedule

import (
	"time"

	"proxy_dispatcher/internal/settings"
)

// tolerance 是一档灵敏度对应的数值。
type tolerance struct {
	// failures 是连续失败几次才换
	failures int
	// incidents 是 unreliableWindow 内出几次故障就换，即使每次复查都碰巧成功
	incidents int
	// recovery 是靠前的来源恢复后，持续正常多久才换回去
	recovery time.Duration
	// pause 是当前出口没有失效时，两次切换的最短间隔
	pause time.Duration
	// 延迟同时满足两个条件才算明显更快，避免在相近的节点之间来回切换
	fasterRatio float64
	fasterGain  time.Duration
}

func toleranceOf(sensitivity settings.Sensitivity) tolerance {
	switch sensitivity {
	case settings.SensitivityHigh:
		return tolerance{failures: 2, incidents: 1, recovery: 2 * time.Minute, pause: time.Minute, fasterRatio: 0.8, fasterGain: 30 * time.Millisecond}
	case settings.SensitivityLow:
		return tolerance{failures: 3, incidents: 4, recovery: 30 * time.Minute, pause: 10 * time.Minute, fasterRatio: 0.5, fasterGain: 100 * time.Millisecond}
	default:
		return tolerance{failures: 2, incidents: 2, recovery: 5 * time.Minute, pause: time.Minute, fasterRatio: 0.7, fasterGain: 50 * time.Millisecond}
	}
}
