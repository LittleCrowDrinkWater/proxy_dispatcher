package source

import "time"

// SubscriptionDetails 是给用户看的订阅状态。
type SubscriptionDetails struct {
	UpdatedAt time.Time
	Usage     *Usage
	// Failure 不为空时表示最近一次更新失败，仍在使用之前的节点
	Failure error
}
