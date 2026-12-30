package mihomo

import "proxy_dispatcher/internal/routing"

// RuleSetDirectory 在工作目录之内，mihomo 只允许读取那里的文件。
const RuleSetDirectory = "page_rules"

func RuleSetPath(name string) string {
	return RuleSetDirectory + "/" + name + ".yaml"
}

func buildRuleProviders(sets []routing.RuleSet) map[string]map[string]any {
	providers := make(map[string]map[string]any, len(sets))
	for _, set := range sets {
		providers[set.Name] = map[string]any{"type": "file", "behavior": "classical", "format": "yaml", "path": "./" + RuleSetPath(set.Name)}
	}
	return providers
}
