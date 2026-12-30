package status

// Route 说明流量命中了哪条规则，走了哪个出口。
type Route struct {
	// Service 为空表示命中的是固定直连的规则
	Service   string `json:"service"`
	Outlet    string `json:"outlet"`
	RuleKind  string `json:"rule_kind"`
	RuleValue string `json:"rule_value"`
}
