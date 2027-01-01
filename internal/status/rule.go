package status

import "time"

// PageRules 作为 Kind 时表示页面上添加的一组规则，Value 是它们匹配流量的方式。
const PageRules = "PageRules"

// KnownForeignSites 作为 Kind 时表示按名单识别的国外网站，没有 Value。
const KnownForeignSites = "KnownForeignSites"

// Rule 是一条分流规则，按顺序匹配，命中后不再看后面的。
type Rule struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
	// Service 为空表示固定直连，或者屏蔽
	Service   string `json:"service"`
	IsBlocked bool   `json:"is_blocked"`
	// Count 只在 Kind 为 PageRules 时有值，是页面上添加的规则条数
	Count int `json:"count,omitzero"`
	// HitCount 从 mihomo 启动时开始统计
	HitCount  int64     `json:"hit_count"`
	LastHitAt time.Time `json:"last_hit_at,omitzero"`
}
