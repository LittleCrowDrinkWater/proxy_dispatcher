package status

import "time"

// SourceUsage 是机场提供的流量和到期时间。
type SourceUsage struct {
	UsedBytes int64 `json:"used_bytes"`
	// TotalBytes 为零表示没有说明上限
	TotalBytes int64     `json:"total_bytes"`
	ExpiresAt  time.Time `json:"expires_at,omitzero"`
}
