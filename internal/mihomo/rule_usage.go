package mihomo

import "time"

// RuleUsage 从 mihomo 启动时开始统计，检测请求不经过规则，不计算在内。
type RuleUsage struct {
	HitCount int64 `json:"hitCount"`
	// HitAt 在从未命中时是 1970-01-01，不是零值
	HitAt time.Time `json:"hitAt"`
}
