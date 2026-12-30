package monitor

import "time"

type Timing struct {
	Interval time.Duration
	// RecheckDelay 是当前出口第一次失败后，到复查之前的等待时间
	RecheckDelay time.Duration
	// RetryDelay 是仍有服务异常时，到下一轮的间隔
	RetryDelay   time.Duration
	OfflineDelay time.Duration
	// SampleInterval 是给同一个出口测延迟的间隔，每次测一下，取最近几次的中位数
	SampleInterval time.Duration
	// ScreenInterval 用于一直没有响应的出口，以及有缺陷但还能用时的重新搜索
	ScreenInterval time.Duration
	ScreenTimeout  time.Duration
	// SearchInterval 是全部候选都不可用时，两次搜索之间的最短间隔
	SearchInterval time.Duration
}

func DefaultTiming() Timing {
	return Timing{
		Interval:       30 * time.Second,
		RecheckDelay:   2 * time.Second,
		RetryDelay:     5 * time.Second,
		OfflineDelay:   10 * time.Second,
		SampleInterval: 200 * time.Second,
		ScreenInterval: 10 * time.Minute,
		ScreenTimeout:  3 * time.Second,
		SearchInterval: time.Minute,
	}
}
