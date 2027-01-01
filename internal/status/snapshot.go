package status

import "time"

// Snapshot 是某一时刻的完整状态，发布之后不再修改。
type Snapshot struct {
	// Version 是本程序的版本号。它变了说明程序更新过，页面要重新加载
	Version    string    `json:"version"`
	Phase      Phase     `json:"phase"`
	ListenPort int       `json:"listen_port"`
	StartedAt  time.Time `json:"started_at"`
	// ListenPortConflict 不为空时，代理正在等这个端口空出来
	ListenPortConflict *PortConflict `json:"listen_port_conflict"`
	// PageConflict 不为空时，页面临时用了别的端口
	PageConflict *PortConflict `json:"page_conflict"`
	// CoreVersion 在 mihomo 启动之前为空
	CoreVersion string      `json:"core_version"`
	UpdatedAt   time.Time   `json:"updated_at,omitzero"`
	NextCheckAt time.Time   `json:"next_check_at,omitzero"`
	IsOffline   bool        `json:"is_offline"`
	Control     Control     `json:"control"`
	SystemProxy SystemProxy `json:"system_proxy"`
	Tun         Tun         `json:"tun"`
	// ActiveTunSources 是 TUN 正开着、会截走直连流量的来源，它们会影响直连对照
	ActiveTunSources []string  `json:"active_tun_sources"`
	Services         []Service `json:"services"`
	// RemovedServices 是配置文件里有、但用户在页面上删除了的服务，可以恢复
	RemovedServices []string `json:"removed_services"`
	Outlets         []Outlet `json:"outlets"`
	// Sources 按优先顺序排列
	Sources []Source `json:"sources"`
	// IsSourceOrderCustom 为假表示用户没有调整过，各服务使用配置里自己的顺序
	IsSourceOrderCustom bool `json:"is_source_order_custom"`
	// Speeds 的键是出口名称，只有手动测过的才有
	Speeds map[string]OutletSpeed `json:"speeds"`
	// Events 从新到旧排列
	Events []Event `json:"events"`
}
