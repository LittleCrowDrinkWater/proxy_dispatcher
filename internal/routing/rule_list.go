package routing

import (
	"cmp"
	"slices"
	"strings"
)

const ruleLimit = 500

// Put 添加一条已经检查过的规则，匹配同样流量的规则会被它取代。
func Put(rules []Rule, added Rule) ([]Rule, error) {
	kept := Remove(rules, added.Kind, added.Value)
	if len(kept) >= ruleLimit {
		return nil, ProblemTooMany
	}
	kept = append(kept, added)
	slices.SortFunc(kept, func(left, right Rule) int {
		return cmp.Or(strings.Compare(string(left.Kind), string(right.Kind)), strings.Compare(left.Value, right.Value))
	})
	return kept, nil
}

// Retarget 在服务改名后，让指向它的规则跟着改。
func Retarget(rules []Rule, service, renamed string) []Rule {
	updated := slices.Clone(rules)
	for i := range updated {
		if updated[i].Action == ActionService && updated[i].Service == service {
			updated[i].Service = renamed
		}
	}
	return updated
}

func Remove(rules []Rule, kind Kind, value string) []Rule {
	removed := Rule{Kind: kind, Value: value}
	return slices.DeleteFunc(slices.Clone(rules), func(rule Rule) bool { return rule.matchesSameTraffic(removed) })
}
