package schedule

import (
	"slices"
	"time"
)

const (
	// 每轮检测相隔 30 秒，同一轮里的复查只算一次故障
	incidentGap = 20 * time.Second
	// recordMemory 是排序时考虑多久以内的故障
	recordMemory = 3 * time.Hour

	// 每次复查都碰巧成功的出口，连续失败的次数永远达不到要求，要看一段时间内出过几次故障
	unreliableWindow = 10 * time.Minute
)

// trackRecord 是一个出口出过故障的时间，从旧到新排列。
type trackRecord []time.Time

func (record trackRecord) add(now time.Time) trackRecord {
	if len(record) > 0 && now.Sub(record[len(record)-1]) < incidentGap {
		return record
	}
	// 必须复制：取出的 Status 与这里共用同一段内存
	kept := slices.DeleteFunc(slices.Clone(record), func(at time.Time) bool { return now.Sub(at) > recordMemory })
	return append(kept, now)
}

func (record trackRecord) countWithin(window time.Duration, now time.Time) int {
	count := 0
	for _, at := range record {
		if now.Sub(at) <= window {
			count++
		}
	}
	return count
}
