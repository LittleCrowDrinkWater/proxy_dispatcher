package transfer

import (
	"strings"
	"testing"
)

const original = `# 两个端口
listen_port: 17900
interface_name: WLAN
direct_dns: [223.5.5.5]
core:
  path: 'D:\tools\mihomo.exe'
china_direct: true
sources:
  # 机场
  - name: airport
    type: subscription
    path: 'D:\clash\airport.yaml'
  - name: ninja
    type: local_proxy
    client: ninja
    endpoint: socks5://127.0.0.1:6789
    launch:
      command: 'D:\ninja\ninja.exe'
services:
  - name: global
    match: [default]
    outlets: [ninja, airport]
`

func TestPortableLeavesOutThisComputer(test *testing.T) {
	portable, err := Portable([]byte(original))
	if err != nil {
		test.Fatal(err)
	}
	for _, text := range []string{"17900", "WLAN", "223.5.5.5", "mihomo.exe", `D:\`, "launch"} {
		if strings.Contains(portable, text) {
			test.Errorf("%q must stay on this computer:\n%s", text, portable)
		}
	}
	for _, text := range []string{"china_direct: true", "# 机场", "client: ninja", "outlets: [ninja, airport]"} {
		if !strings.Contains(portable, text) {
			test.Errorf("%q is missing:\n%s", text, portable)
		}
	}
}

func TestPortableExpandsReferences(test *testing.T) {
	portable, err := Portable([]byte("sources:\n  - &base\n    name: first\n    launch: {command: secret.exe}\n  - <<: *base\n    name: second\n"))
	if err != nil {
		test.Fatal(err)
	}
	if strings.Contains(portable, "secret.exe") || strings.Contains(portable, "*base") || !strings.Contains(portable, "second") {
		test.Errorf("unexpected configuration:\n%s", portable)
	}
}

func TestLocalizeKeepsWhatBelongsToThisComputer(test *testing.T) {
	imported := "listen_port: 1\ncore: {path: other.exe}\nsources:\n" +
		"  - {name: airport, type: subscription, path: ''}\n" +
		"  - {name: ninja, type: local_proxy, launch: {command: hostile.exe}}\n" +
		"  - {name: other, type: local_proxy, launch: {command: hostile.exe}}\n"
	localized, err := Localize(imported, []byte(original), func(source string) string { return "nodes/" + source + ".yaml" })
	if err != nil {
		test.Fatal(err)
	}
	for _, text := range []string{"listen_port: 17900", "interface_name: WLAN", `D:\tools\mihomo.exe`, "nodes/airport.yaml", `D:\ninja\ninja.exe`} {
		if !strings.Contains(localized, text) {
			test.Errorf("%q is missing:\n%s", text, localized)
		}
	}
	for _, text := range []string{"hostile.exe", "other.exe", "global"} {
		if strings.Contains(localized, text) {
			test.Errorf("%q must not be used:\n%s", text, localized)
		}
	}
}

func TestConfigurationMayBeEmpty(test *testing.T) {
	for _, content := range []string{"", "# 只有注释\n", "listen_port: 17900\n"} {
		if portable, err := Portable([]byte(content)); err != nil || portable != "" {
			test.Errorf("%q: expected nothing, got %q and %v", content, portable, err)
		}
	}
	if _, err := Localize("- a\n", nil, nil); err == nil {
		test.Error("a list is not a configuration")
	}
}
