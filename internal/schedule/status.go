package schedule

import (
	"math"
	"time"

	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/settings"
)

const (
	// 超过这个时间没有检测，之前的结果不能再用来决定切换
	freshnessLimit = 3 * time.Minute
	// 最近失败过的出口在这段时间内排到同级的后面
	failureMemory = 10 * time.Minute

	// 带宽随时在变，测得的下载用时只在这段时间内用来排序
	loadMemory = time.Hour
	// 没有测过下载的出口按这个用时排序：比实测快的靠后，比实测慢的靠前
	assumedLoad = 300 * time.Millisecond

	// 打开网站持续这么慢才算慢。检测每 30 秒一次，要连续观察几分钟，偶尔慢一次不算
	sluggishResponse = time.Second
	responseLimit    = 10
)

// Status 是一个出口的检测记录。
type Status struct {
	Verdict probe.Verdict
	// Failures 是连续没有判定为正常的次数
	Failures     int
	HealthySince time.Time
	CheckedAt    time.Time
	// Delay 是最近几次延迟的中位数，为零且 ScreenedAt 不为零时表示都没有响应
	Delay      time.Duration
	ScreenedAt time.Time
	samples    delaySamples
	// ConfirmedAt 是最近一次通过完整检测和稳定性检查的时间
	ConfirmedAt time.Time
	// Load 是下载一小段数据的用时，为零且 LoadedAt 不为零时表示没有测出来
	Load     time.Duration
	LoadedAt time.Time
	// responses 是最近几次打开检测网站的用时
	responses delaySamples
	record    trackRecord
	// IsPartial 表示有的检测网站经它打不开，而经其他出口可以
	IsPartial bool
}

func (status Status) isFresh(now time.Time) bool {
	return !status.CheckedAt.IsZero() && now.Sub(status.CheckedAt) <= freshnessLimit
}

func (status Status) IsHealthy(now time.Time) bool {
	return status.Verdict == probe.VerdictHealthy && status.isFresh(now)
}

// IsUsable 包括有缺陷但仍然能用的出口，没有更好的选择时胜过拒绝请求。
func (status Status) IsUsable(now time.Time) bool {
	return status.IsHealthy(now) || (status.Verdict == probe.VerdictUnstable || status.Verdict == probe.VerdictDegraded) && status.isFresh(now)
}

func (status Status) IsUnresponsive() bool {
	return !status.ScreenedAt.IsZero() && status.Delay == 0
}

// Samples 返回已有几次延迟结果，最多 SampleLimit 次。
func (status Status) Samples() int {
	return len(status.samples)
}

// HasMissed 表示最近一次测延迟没有响应，而之前有过。
func (status Status) HasMissed() bool {
	return status.Delay > 0 && len(status.samples) > 0 && status.samples[len(status.samples)-1] == 0
}

// IsUnreliable 表示最近反复出故障，即使现在正好能用。
func (status Status) IsUnreliable(sensitivity settings.Sensitivity, now time.Time) bool {
	return status.record.countWithin(unreliableWindow, now) >= toleranceOf(sensitivity).incidents
}

// Incidents 返回最近几小时出过几次故障。
func (status Status) Incidents(now time.Time) int {
	return status.record.countWithin(recordMemory, now)
}

// expectedWait 用来比较同一级的出口：延迟按故障次数成倍增加，再加上下载用时。
func (status Status) expectedWait(now time.Time) time.Duration {
	if status.Delay == 0 {
		return math.MaxInt64
	}
	load := assumedLoad
	if status.Load > 0 && now.Sub(status.LoadedAt) <= loadMemory {
		load = status.Load
	}
	return status.Delay*time.Duration(1+status.Incidents(now)) + load
}

// isSluggishBeside 表示出口持续很慢，而 other 明显更快。
func (status Status) isSluggishBeside(other Status, now time.Time) bool {
	if len(status.responses) < responseLimit || other.Delay == 0 {
		return false
	}
	response := status.responses.typical()
	// 整个网络都慢时每个出口都慢，只比延迟会换来换去
	return response >= sluggishResponse && 2*other.expectedWait(now) <= response && 2*other.responses.typical() <= response
}

func (status Status) hasFailedRecently(now time.Time) bool {
	return status.Failures > 0 && now.Sub(status.CheckedAt) <= failureMemory
}
