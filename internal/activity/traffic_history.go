package activity

import (
	"slices"
	"sync"

	"proxy_dispatcher/internal/status"
)

// 每秒一个，共五分钟
const sampleLimit = 300

// TrafficHistory 保留最近的速度，页面打开时就能看到之前的曲线。
type TrafficHistory struct {
	mutex   sync.Mutex
	traffic status.Traffic
}

func (history *TrafficHistory) Add(sample status.TrafficSample, uploadTotal, downloadTotal int64) {
	history.mutex.Lock()
	defer history.mutex.Unlock()
	samples := append(history.traffic.Samples, sample)
	if excess := len(samples) - sampleLimit; excess > 0 {
		samples = slices.Delete(samples, 0, excess)
	}
	history.traffic = status.Traffic{Samples: samples, UploadTotal: uploadTotal, DownloadTotal: downloadTotal}
}

func (history *TrafficHistory) Traffic() status.Traffic {
	history.mutex.Lock()
	defer history.mutex.Unlock()
	copied := history.traffic
	copied.Samples = append(make([]status.TrafficSample, 0, len(copied.Samples)), copied.Samples...)
	return copied
}
