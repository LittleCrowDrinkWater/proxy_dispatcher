package routing

import (
	"net/netip"
	"strings"
)

// RuleSet 是去向相同的一组规则，单独放在一个文件里。改动后只需让 mihomo 重新读取这个文件，已有的连接不会断开。
type RuleSet struct {
	Name    string
	Kind    Kind
	Action  Action
	Service string
}

// NewRuleSets 按匹配的先后列出全部规则文件，没有规则的也包括在内：增减文件要重新加载整个配置。
//
// 屏蔽的程序最先，否则它访问已经指定过的网站时拦不住。其他程序规则最后，
// 这样「某个浏览器直连」不会让 Claude 也跟着直连。
func NewRuleSets(services []Service) []RuleSet {
	targets := []RuleSet{{Action: ActionBlock}, {Action: ActionDirect}}
	for _, service := range services {
		targets = append(targets, RuleSet{Action: ActionService, Service: service.Name})
	}
	sets := []RuleSet{newRuleSet(KindProgram, targets[0])}
	for _, kind := range []Kind{KindSite, KindNetwork, KindProgram} {
		for _, target := range targets {
			if kind != KindProgram || target.Action != ActionBlock {
				sets = append(sets, newRuleSet(kind, target))
			}
		}
	}
	return sets
}

func newRuleSet(kind Kind, target RuleSet) RuleSet {
	target.Kind = kind
	target.Name = strings.Join([]string{"page", string(kind), string(target.Action)}, "_")
	if target.Service != "" {
		target.Name += "_" + target.Service
	}
	return target
}

// PrecedesConfigured 表示这一组排在配置文件里的网站之前。
func (set RuleSet) PrecedesConfigured() bool {
	return set.Kind == KindSite || set.Action == ActionBlock && set.Kind == KindProgram
}

func (set RuleSet) Holds(rule Rule) bool {
	return rule.Kind == set.Kind && rule.hasSameTarget(Rule{Action: set.Action, Service: set.Service})
}

// Lines 生成规则文件的内容，rules 是全部有效的规则。
//
// 各个文件只能依次匹配，范围小的规则可能排在后面，所以范围大的规则要排除去向不同的小范围。
func (set RuleSet) Lines(rules []Rule) []string {
	lines := []string{}
	for _, rule := range rules {
		if !set.Holds(rule) {
			continue
		}
		var exceptions strings.Builder
		for _, other := range rules {
			if !rule.hasSameTarget(other) && rule.covers(other) {
				exceptions.WriteString(",(NOT,((" + other.condition() + ")))")
			}
		}
		if exceptions.Len() == 0 {
			lines = append(lines, rule.condition())
			continue
		}
		lines = append(lines, "AND,(("+rule.condition()+")"+exceptions.String()+")")
	}
	return lines
}

// covers 表示 other 匹配的流量是 rule 的一部分。
func (rule Rule) covers(other Rule) bool {
	if rule.Kind != other.Kind {
		return false
	}
	switch rule.Kind {
	case KindSite:
		return strings.HasSuffix(other.Value, "."+rule.Value)
	case KindNetwork:
		return rule.Value != other.Value && contains(netip.MustParsePrefix(rule.Value), netip.MustParsePrefix(other.Value))
	default:
		return false
	}
}

func (rule Rule) condition() string {
	switch rule.Kind {
	case KindSite:
		return "DOMAIN-SUFFIX," + rule.Value
	case KindNetwork:
		return "IP-CIDR," + rule.Value
	default:
		return "PROCESS-NAME," + rule.Value
	}
}
