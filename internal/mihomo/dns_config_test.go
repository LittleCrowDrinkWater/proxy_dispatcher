package mihomo

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestForeignDomainsAreResolvedThroughTheDefaultService(test *testing.T) {
	cases := map[string]struct {
		change         func(input *ConfigInput)
		expectedDirect []string
		expectedMode   string
	}{
		"system dns":     {func(*ConfigInput) {}, []string{"system"}, "redir-host"},
		"configured dns": {func(input *ConfigInput) { input.DirectDNS = []string{"192.0.2.53"} }, []string{"192.0.2.53"}, "redir-host"},
		"tun":            {func(input *ConfigInput) { input.Tun = &TunInput{PhysicalAdapter: "WLAN"} }, []string{"dhcp://WLAN"}, "fake-ip"},
		"tun with configured dns": {func(input *ConfigInput) {
			input.Tun, input.DirectDNS = &TunInput{PhysicalAdapter: "WLAN"}, []string{"192.0.2.53"}
		}, []string{"192.0.2.53"}, "fake-ip"},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			input := testInput()
			input.ForeignDNS = []string{"https://192.0.2.8/dns-query", "https://192.0.2.9/dns-query"}
			testCase.change(&input)
			dns := BuildConfig(input)["dns"].(map[string]any)
			if expected := []string{"https://192.0.2.8/dns-query#service_global", "https://192.0.2.9/dns-query#service_global"}; !reflect.DeepEqual(dns["nameserver"], expected) {
				test.Errorf("foreign domains are resolved by %v", dns["nameserver"])
			}
			// 节点的域名经过代理查询会形成死循环
			for _, purpose := range []string{"direct-nameserver", "proxy-server-nameserver"} {
				if !reflect.DeepEqual(dns[purpose], testCase.expectedDirect) {
					test.Errorf("%s is %v", purpose, dns[purpose])
				}
			}
			policies := dns["nameserver-policy"].(map[string]any)
			for domains, servers := range policies {
				if !reflect.DeepEqual(servers, testCase.expectedDirect) {
					test.Errorf("%s is resolved by %v", domains, servers)
				}
			}
			if len(policies) != 2 || policies[domesticDomains] == nil {
				test.Errorf("unexpected policies %v", policies)
			}
			if dns["enhanced-mode"] != testCase.expectedMode {
				test.Errorf("unexpected mode %v", dns["enhanced-mode"])
			}
		})
	}
}

func TestKnownForeignSitesSkipTheAddressRules(test *testing.T) {
	isForeign := func(rule string) bool { return strings.HasPrefix(rule, "AND,((GEOSITE,geolocation-!cn)") }
	input := testInput()
	input.ForeignDNS = ForeignDNSServers
	rules := BuildConfig(input)["rules"].([]string)
	foreign, configured, address := slices.IndexFunc(rules, isForeign), slices.Index(rules, "DOMAIN-SUFFIX,claude.ai,service_claude"), slices.Index(rules, "IP-CIDR,10.0.0.0/8,DIRECT")
	if foreign < configured || foreign > address || !strings.HasSuffix(rules[foreign], ",service_global") {
		test.Errorf("the rule is at the wrong place: %v", rules)
	}
	input.ForeignDNS = nil
	if slices.ContainsFunc(BuildConfig(input)["rules"].([]string), isForeign) {
		test.Error("the rule needs the list of domains")
	}
}
