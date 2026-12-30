package monitor

import (
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/probe"
)

type inspectionJob struct {
	target    outlet.Outlet
	quickSite string
	// isStrict 要求成功一次之后仍然检查稳定性
	isStrict bool
	// isRecheck 表示 quickSite 是已知打不开的网站，再次失败不说明出口时好时坏
	isRecheck bool
	// pause 是检测之前的等待时间，避免把一次短暂的抖动查成两次失败
	pause time.Duration
}

// needsStabilityCheck 在快速检测失败、其余地址却能打开时也返回真：这正是时好时坏的表现，不能因为后来打开了就算正常。
func (job inspectionJob) needsStabilityCheck(observation probe.Observation) bool {
	hasQuickFailed := job.quickSite != "" && !job.isRecheck && observation.Complete
	return job.target.Kind != outlet.KindDirect && len(observation.Opened) > 0 && (job.isStrict || hasQuickFailed)
}
