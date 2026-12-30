package routing

import "strings"

// Rule 是用户在页面上添加的一条分流规则。
type Rule struct {
	Kind  Kind   `json:"kind"`
	Value string `json:"value"`
	// Service 只在 Action 为 ActionService 时填写
	Action  Action `json:"action"`
	Service string `json:"service"`
}

func (rule Rule) matchesSameTraffic(other Rule) bool {
	return rule.Kind == other.Kind && strings.EqualFold(rule.Value, other.Value)
}

func (rule Rule) hasSameTarget(other Rule) bool {
	return rule.Action == other.Action && rule.Service == other.Service
}
