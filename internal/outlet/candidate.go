package outlet

// Candidate 是某个服务可以使用的出口，Tier 是它在该服务候选列表中的位置，越小越优先。
type Candidate struct {
	Outlet
	Tier int
	// IsManualOnly 表示只能由用户手动选定，不参与自动切换
	IsManualOnly bool
}
