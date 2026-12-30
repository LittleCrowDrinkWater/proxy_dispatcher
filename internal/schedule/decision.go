package schedule

type Action string

const (
	ActionKeep   Action = "keep"
	ActionSwitch Action = "switch"
	// ActionSearch 表示已知的候选都不可用，需要检测更多候选后重新决策
	ActionSearch Action = "search"
	ActionReject Action = "reject"
)

type Reason string

const (
	ReasonNoOutlet Reason = "no_outlet_selected"
	ReasonFailed   Reason = "current_outlet_failed"
	// ReasonUnstable 表示当前出口时好时坏，已经建立的连接通常还能使用
	ReasonUnstable Reason = "current_outlet_unstable"
	// ReasonPartial 表示有的网站经当前出口打不开
	ReasonPartial Reason = "current_outlet_misses_sites"
	// ReasonRegion 表示直连所在的地区不能使用这个服务，或者直连打不开它
	ReasonRegion Reason = "direct_region_unsupported"
	// ReasonReordered 表示用户改了来源的顺序
	ReasonReordered Reason = "source_order_changed"
	ReasonPreferred Reason = "preferred_outlet_recovered"
	ReasonFaster    Reason = "faster_outlet_found"
	// ReasonManualOnly 表示当前出口只能手动选定，而用户已经恢复自动或改了配置
	ReasonManualOnly Reason = "current_outlet_is_manual_only"
	// ReasonExcluded 表示用户改了设置，当前出口不再属于这个服务
	ReasonExcluded Reason = "current_outlet_excluded"
)

// Decision 中的 Outlet 只在 Action 为 ActionSwitch 时有值。
type Decision struct {
	Action Action
	Outlet string
	Reason Reason
}
