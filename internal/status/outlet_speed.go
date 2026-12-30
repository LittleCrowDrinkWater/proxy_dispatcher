package status

import "time"

// OutletSpeed 是用户手动测得的下载速度，只供参考，不影响自动选择。
type OutletSpeed struct {
	BitsPerSecond int64     `json:"bits_per_second"`
	MeasuredAt    time.Time `json:"measured_at"`
}
