package status

import "time"

type Outlet struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Source string `json:"source"`
	// Region 是从名称认出的国家或地区代码，认不出时为空
	Region string `json:"region"`
	// Verdict 为空表示没有细查过
	Verdict           string    `json:"verdict"`
	CheckedAt         time.Time `json:"checked_at,omitzero"`
	HealthySince      time.Time `json:"healthy_since,omitzero"`
	DelayMilliseconds int64     `json:"delay_milliseconds"`
	// IsUnresponsive 表示测延迟时没有响应
	IsUnresponsive bool `json:"is_unresponsive"`
	// RecentIncidents 是最近 3 小时出过几次故障，次数越多，自动选择时越靠后
	RecentIncidents int `json:"recent_incidents"`
}
