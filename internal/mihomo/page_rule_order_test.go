package mihomo

import (
	"slices"
	"testing"

	"proxy_dispatcher/internal/routing"
)

func TestPageRulesAreMatchedInASafeOrder(test *testing.T) {
	input := ConfigInput{
		BypassProcesses: []string{"ninja.exe"},
		ChinaDirect:     true,
		Services:        []ServiceGroup{{Name: "claude", Domains: []string{"claude.ai"}}, {Name: "global", IsDefault: true}},
		RuleSets:        routing.NewRuleSets([]routing.Service{{Name: "claude"}, {Name: "global"}}),
	}
	expected := []string{
		"PROCESS-NAME,ninja.exe,DIRECT",
		"GEOIP,LAN,DIRECT,no-resolve",
		"RULE-SET,page_program_block,REJECT",
		"RULE-SET,page_site_block,REJECT",
		"RULE-SET,page_site_direct,DIRECT",
		"RULE-SET,page_site_service_claude,service_claude",
		"RULE-SET,page_site_service_global,service_global",
		"DOMAIN-SUFFIX,claude.ai,service_claude",
		"RULE-SET,page_network_block,REJECT",
		"RULE-SET,page_network_direct,DIRECT",
		"RULE-SET,page_network_service_claude,service_claude",
		"RULE-SET,page_network_service_global,service_global",
		"RULE-SET,page_program_direct,DIRECT",
		"RULE-SET,page_program_service_claude,service_claude",
		"RULE-SET,page_program_service_global,service_global",
		"IP-CIDR,10.0.0.0/8,DIRECT",
		"IP-CIDR,172.16.0.0/12,DIRECT",
		"IP-CIDR,192.168.0.0/16,DIRECT",
		"GEOIP,CN,DIRECT",
		"MATCH,service_global",
	}
	config := BuildConfig(input)
	if rules := config["rules"].([]string); !slices.Equal(rules, expected) {
		test.Errorf("unexpected rules %q", rules)
	}
	if providers := config["rule-providers"].(map[string]map[string]any); len(providers) != len(input.RuleSets) || providers["page_site_direct"]["path"] != "./page_rules/page_site_direct.yaml" {
		test.Errorf("unexpected rule providers %v", providers)
	}
	input.ChinaDirect = false
	// 没有别的规则需要解析时，不能为了 IP 段让每个网站都先查一次本地 DNS
	if rules := BuildConfig(input)["rules"].([]string); !slices.Contains(rules, "RULE-SET,page_network_direct,DIRECT,no-resolve") {
		test.Errorf("network rules would resolve every domain: %q", rules)
	}
}
