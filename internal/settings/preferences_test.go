package settings

import (
	"errors"
	"slices"
	"testing"
)

func newConfigured() *Settings {
	return &Settings{
		ListenPort: 17900, WebPort: 17901, TrayIcon: true, ProbeSlots: 6, DirectDNS: []string{"system"}, Core: CoreSettings{Path: "mihomo"},
		Sources: []SourceSettings{{
			Name: "client", Type: SourceTypeLocalProxy, Endpoint: "socks5://127.0.0.1:6789", Client: ClientNinja, ClientAddress: "http://127.0.0.1:9190",
		}, {Name: "remote", Type: SourceTypeLocalProxy, Endpoint: "socks5://192.0.2.1:7777"}},
		Services: []ServiceSettings{{Name: "global", Match: []string{DefaultMatch}, Outlets: []string{"client"}, Policy: PolicySticky}},
	}
}

func TestUnusablePreferencesAreRefused(test *testing.T) {
	cases := map[string]struct {
		change   func(values *Preferences)
		expected error
	}{
		"nothing changed":         {func(*Preferences) {}, nil},
		"other ports":             {func(values *Preferences) { values.ListenPort, values.WebPort = 18000, 65535 }, nil},
		"swapped ports":           {func(values *Preferences) { values.ListenPort, values.WebPort = 17901, 17900 }, nil},
		"port of a remote server": {func(values *Preferences) { values.ListenPort = 7777 }, nil},
		"same port":               {func(values *Preferences) { values.WebPort = 17900 }, ProblemPortsEqual},
		"system port":             {func(values *Preferences) { values.ListenPort = 1023 }, ProblemPortInvalid},
		"port out of range":       {func(values *Preferences) { values.WebPort = 65536 }, ProblemPortInvalid},
		"no page":                 {func(values *Preferences) { values.WebPort = 0 }, ProblemPortInvalid},
		"port of the client":      {func(values *Preferences) { values.ListenPort = 6789 }, ProblemPortOfSource},
		"page of the client":      {func(values *Preferences) { values.WebPort = 9190 }, ProblemPortOfSource},
		"page browsers refuse":    {func(values *Preferences) { values.WebPort = 6000 }, ProblemWebPortBlocked},
		"entrance on that port":   {func(values *Preferences) { values.ListenPort = 6000 }, nil},
		"servers": {func(values *Preferences) {
			values.DirectDNS = []string{"223.5.5.5", "223.5.5.5:53", "https://223.5.5.5/dns-query", "tls://1.1.1.1:853", "2400:3200::1", "[2400:3200::1]:53", "tls://[2400:3200::1]:853"}
		}, nil},
		"no servers":       {func(values *Preferences) { values.DirectDNS = nil }, nil},
		"server by name":   {func(values *Preferences) { values.DirectDNS = []string{"https://dns.example/dns-query"} }, ProblemServerInvalid},
		"unknown protocol": {func(values *Preferences) { values.DirectDNS = []string{"ftp://1.1.1.1"} }, ProblemServerInvalid},
		"server port":      {func(values *Preferences) { values.DirectDNS = []string{"1.1.1.1:99999"} }, ProblemServerInvalid},
		"server port zero": {func(values *Preferences) { values.DirectDNS = []string{"https://1.1.1.1:0/dns-query"} }, ProblemServerInvalid},
		"empty server":     {func(values *Preferences) { values.DirectDNS = []string{""} }, ProblemServerInvalid},
		"too many servers": {func(values *Preferences) { values.DirectDNS = slices.Repeat([]string{"1.1.1.1"}, 9) }, ProblemServerInvalid},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			configured := newConfigured()
			values := configured.Preferences()
			testCase.change(&values)
			changed, err := configured.WithPreferences(values)
			if !errors.Is(err, testCase.expected) {
				test.Fatalf("expected %v, got %v", testCase.expected, err)
			}
			if err == nil && (changed.ListenPort != values.ListenPort || changed.WebPort != values.WebPort || !slices.Equal(changed.DirectDNS, values.DirectDNS)) {
				test.Errorf("the values were not used: %+v", changed)
			}
		})
	}
}

func TestPreferencesDoNotChangeTheConfiguration(test *testing.T) {
	configured := newConfigured()
	values := configured.Preferences()
	values.ListenPort, values.TrayIcon, values.StrictRoute, values.InterfaceName, values.DirectDNS[0] = 18000, false, true, "WLAN", "1.1.1.1"
	changed, err := configured.WithPreferences(values)
	if err != nil {
		test.Fatal(err)
	}
	if changed.TrayIcon || !changed.Tun.StrictRoute || changed.InterfaceName != "WLAN" {
		test.Errorf("unexpected settings %+v", changed)
	}
	if configured.ListenPort != 17900 || !configured.TrayIcon || configured.DirectDNS[0] != "system" {
		test.Errorf("the configuration was changed: %+v", configured)
	}
}
