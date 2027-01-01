package mihomo

const (
	ruleSetType = "RuleSet"
	// 只有识别常见国外网站的那一条规则是组合条件，页面上的规则都放在规则文件里
	combinedType = "AND"
)

// IsKnownForeignRule 判断这一类规则是不是用来识别常见国外网站的。
func IsKnownForeignRule(ruleType string) bool {
	return ruleType == combinedType
}

// Rule 是 mihomo 正在使用的一条分流规则。
type Rule struct {
	Type    string    `json:"type"`
	Payload string    `json:"payload"`
	Proxy   string    `json:"proxy"`
	Usage   RuleUsage `json:"extra"`
}

// IsRuleSet 表示这一条引用的是规则文件，Payload 是它的名称。
func (rule Rule) IsRuleSet() bool {
	return rule.Type == ruleSetType
}

// IsBlocked 表示命中的流量会被拒绝。
func (rule Rule) IsBlocked() bool {
	return rule.Proxy == RejectOutlet
}

// Service 返回规则指向的服务，固定直连的规则返回空字符串。
func (rule Rule) Service() string {
	return serviceOfGroup(rule.Proxy)
}
