package schedule

import (
	"slices"
	"time"
)

const (
	// SampleLimit 是保留最近几次延迟。节点偶尔会突然多出 1 秒，次数太少时中位数也会被带偏
	SampleLimit = 5
	// 连续这么多次没有响应，之前的结果就不能再用
	missLimit = 3
)

// delaySamples 是最近几次测得的用时，从旧到新排列，零表示没有响应。
type delaySamples []time.Duration

func (samples delaySamples) add(delay time.Duration, limit int) delaySamples {
	kept := append(slices.Clone(samples), delay)
	return kept[max(0, len(kept)-limit):]
}

// typical 返回有响应的那几次的中位数，最近连续几次都没有响应时返回零。
func (samples delaySamples) typical() time.Duration {
	hasAnswered := func(delay time.Duration) bool { return delay > 0 }
	if !slices.ContainsFunc(samples[max(0, len(samples)-missLimit):], hasAnswered) {
		return 0
	}
	answered := slices.DeleteFunc(slices.Clone(samples), func(delay time.Duration) bool { return delay == 0 })
	slices.Sort(answered)
	return answered[(len(answered)-1)/2]
}
