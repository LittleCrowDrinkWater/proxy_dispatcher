package mihomo

import (
	"reflect"
	"slices"
	"testing"
)

func testInput() ConfigInput {
	return ConfigInput{
		ListenPort: 17900, ControllerPort: 20000, ControllerSecret: "secret", ProbePorts: []int{20001, 20002}, ChinaDirect: true,
		Proxies:         []map[string]any{{"name": "ninja", "type": "socks5"}},
		Providers:       map[string]map[string]any{"second": {}, "first": {}},
		BypassProcesses: []string{"inet.exe"},
		Services:        []ServiceGroup{{Name: "global", IsDefault: true}, {Name: "claude", Domains: []string{"claude.ai"}}},
	}
}

func TestRulesProtectAgainstLoopsAndEndWithDefaultService(test *testing.T) {
	expected := []string{
		"PROCESS-NAME,inet.exe,DIRECT",
		"GEOIP,LAN,DIRECT,no-resolve",
		"DOMAIN-SUFFIX,claude.ai,service_claude",
		"IP-CIDR,10.0.0.0/8,DIRECT",
		"IP-CIDR,172.16.0.0/12,DIRECT",
		"IP-CIDR,192.168.0.0/16,DIRECT",
		"GEOIP,CN,DIRECT",
		"MATCH,service_global",
	}
	if actual := BuildConfig(testInput())["rules"]; !reflect.DeepEqual(actual, expected) {
		test.Fatalf("expected %v, got %v", expected, actual)
	}
}

func TestEveryGroupRejectsUntilAnOutletIsSelected(test *testing.T) {
	groups := BuildConfig(testInput())["proxy-groups"].([]map[string]any)
	if len(groups) != 4 {
		test.Fatalf("expected 2 services and 2 probe slots, got %d groups", len(groups))
	}
	for _, group := range groups {
		if members := group["proxies"].([]string); !slices.Equal(members, []string{"REJECT", "direct", "ninja"}) {
			test.Errorf("group %v has unexpected members %v", group["name"], members)
		}
		if providers := group["use"].([]string); !slices.Equal(providers, []string{"first", "second"}) {
			test.Errorf("group %v has unexpected providers %v", group["name"], providers)
		}
	}
}

func TestEverythingListensOnLoopbackOnly(test *testing.T) {
	config := BuildConfig(testInput())
	if config["allow-lan"] != false || config["bind-address"] != "127.0.0.1" || config["external-controller"] != "127.0.0.1:20000" {
		test.Error("the proxy or the controller is exposed")
	}
	for i, listener := range config["listeners"].([]map[string]any) {
		if listener["listen"] != "127.0.0.1" || listener["proxy"] != ProbeSlotName(i) {
			test.Errorf("unexpected probe listener: %v", listener)
		}
	}
}

func TestTunIsOffByDefaultAndUsesThePhysicalAdapter(test *testing.T) {
	config := BuildConfig(testInput())
	if config["tun"].(map[string]any)["enable"] != false || config["sniffer"] != nil {
		test.Error("the tun must be off by default")
	}
	input := testInput()
	input.Tun = &TunInput{PhysicalAdapter: "WLAN", StrictRoute: true}
	config = BuildConfig(input)
	tun, dns := config["tun"].(map[string]any), config["dns"].(map[string]any)
	if tun["enable"] != true || tun["strict-route"] != true || tun["auto-detect-interface"] != true {
		test.Errorf("unexpected tun %v", tun)
	}
	// 公司内部域名只有 DHCP 下发的 DNS 能解析
	if !reflect.DeepEqual(dns["nameserver"], []string{"dhcp://WLAN"}) || dns["enhanced-mode"] != "fake-ip" {
		test.Errorf("unexpected dns %v", dns)
	}
	if rules := config["rules"].([]string); rules[0] != "PROCESS-NAME,inet.exe,DIRECT" {
		test.Errorf("traffic of the clients must bypass the tun first, got %v", rules)
	}
	input.InterfaceName = "Ethernet"
	input.DirectDNS = []string{"192.0.2.53"}
	config = BuildConfig(input)
	if config["tun"].(map[string]any)["auto-detect-interface"] != false || !reflect.DeepEqual(config["dns"].(map[string]any)["nameserver"], input.DirectDNS) {
		test.Error("interface_name or direct_dns was not applied")
	}
}

func TestInterfaceAndDNSAreOptional(test *testing.T) {
	config := BuildConfig(testInput())
	if _, exists := config["dns"]; exists {
		test.Error("dns must be omitted when direct_dns is empty")
	}
	input := testInput()
	input.InterfaceName = "WLAN"
	input.DirectDNS = []string{"192.0.2.53"}
	config = BuildConfig(input)
	direct := config["proxies"].([]map[string]any)[0]
	if config["interface-name"] != "WLAN" || direct["interface-name"] != "WLAN" || config["dns"] == nil {
		test.Error("interface_name or direct_dns was not applied")
	}
}
