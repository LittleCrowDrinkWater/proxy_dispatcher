package status

import "time"

// Source 是一个代理来源，它的出口在 Snapshot.Outlets 中。订阅地址等同于密码，不能出现在这里。
type Source struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// IsAdded 表示来源是在页面上添加的，可以在页面上修改和删除
	IsAdded bool `json:"is_added"`
	// UpdatedAt 是上次读到节点的时间，只有订阅才有
	UpdatedAt time.Time `json:"updated_at,omitzero"`
	// Usage 为空表示机场没有提供
	Usage *SourceUsage `json:"usage"`
	// Failure 不为空时，说明最近一次更新为什么失败
	Failure string `json:"failure"`
}
