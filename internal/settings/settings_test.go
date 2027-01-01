package settings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const validSettings = `
core: {path: tools/mihomo.exe}
sources:
  - {name: airport, type: subscription, url: "https://example.com/secret_token"}
  - {name: ninja, type: local_proxy, endpoint: "socks5://127.0.0.1:6789"}
services:
  - {name: claude, match: [claude.ai], policy: sticky, outlets: [direct, "airport:美国|日本"]}
  - {name: global, match: [default], outlets: [ninja, airport]}
`

func loadText(test *testing.T, text string) (*Settings, error) {
	test.Helper()
	path := filepath.Join(test.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		test.Fatal(err)
	}
	return Load(path)
}

func TestLoadAppliesDefaultsAndResolvesPaths(test *testing.T) {
	loaded, err := loadText(test, validSettings)
	if err != nil {
		test.Fatal(err)
	}
	if loaded.ListenPort != 17900 || loaded.ProbeSlots != 6 || !loaded.ChinaDirect {
		test.Errorf("unexpected defaults: %+v", loaded)
	}
	if !filepath.IsAbs(loaded.DataDir) || !filepath.IsAbs(loaded.Core.Path) {
		test.Errorf("paths were not resolved: %q %q", loaded.DataDir, loaded.Core.Path)
	}
	if loaded.Sources[0].Exclude != defaultExclude || loaded.Services[1].Policy != PolicyPreferOrder {
		test.Errorf("source or service defaults are missing")
	}
}

func TestSettingsWorkWithoutAConfigFile(test *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		test.Fatal(err)
	}
	directory := filepath.Dir(executable)
	loaded, err := Default()
	if err != nil {
		test.Fatal(err)
	}
	if loaded.ConfigPath != "" || loaded.DataDir != filepath.Join(directory, "data") || loaded.Core.Path != filepath.Join(directory, "mihomo.exe") {
		test.Errorf("the files must be next to the program: %+v", loaded)
	}
	if len(loaded.Services) != 1 || !loaded.Services[0].IsDefault() || loaded.Services[0].Name != "global" || loaded.Services[0].Policy != PolicyPreferOrder || len(loaded.Services[0].Outlets) != 0 {
		test.Errorf("unexpected services: %+v", loaded.Services)
	}
	if path, err := BesideProgram(); err != nil || path != filepath.Join(directory, "config.yaml") {
		test.Errorf("unexpected path %q, error %v", path, err)
	}
}

func TestServicesAreOptional(test *testing.T) {
	text, _, _ := strings.Cut(validSettings, "services:")
	loaded, err := loadText(test, text)
	if err != nil {
		test.Fatal(err)
	}
	if len(loaded.Services) != 1 || !slices.Equal(loaded.Services[0].Outlets, []string{"airport", "ninja"}) {
		test.Errorf("the default service must use every source in order: %+v", loaded.Services)
	}
	if !filepath.IsAbs(loaded.ConfigPath) || filepath.Base(loaded.ConfigPath) != "config.yaml" {
		test.Errorf("unexpected settings path %q", loaded.ConfigPath)
	}
	if _, err := loadText(test, "services:\n  - {name: main, match: [default]}\n"); err != nil {
		test.Errorf("outlets can be left out while there is no source: %v", err)
	}
}

func TestStrictRouteIsOnUnlessDisabled(test *testing.T) {
	for text, expected := range map[string]bool{validSettings: true, validSettings + "tun: {strict_route: false}\n": false} {
		loaded, err := loadText(test, text)
		if err != nil {
			test.Fatal(err)
		}
		if loaded.Tun.StrictRoute != expected {
			test.Errorf("expected strict route %v, got %v", expected, loaded.Tun.StrictRoute)
		}
	}
}

func TestClientNodesCanBeFilteredByName(test *testing.T) {
	text := strings.NewReplacer("type: local_proxy,", "type: local_proxy, client: ninja,", "[ninja, airport]", `["ninja:日本", airport]`).Replace(validSettings)
	loaded, err := loadText(test, text)
	if err != nil {
		test.Fatal(err)
	}
	if ninja := loaded.Sources[1]; ninja.ClientAddress != defaultNinjaAddress || ninja.Exclude != defaultExclude {
		test.Errorf("client defaults are missing: %+v", ninja)
	}
}

func TestLaunchedClientRunsInTheBackgroundByDefault(test *testing.T) {
	cases := map[string]struct {
		added    string
		expected []string
	}{
		"ninja":            {`client: ninja, launch: {command: ninja/backend.exe}`, []string{"--mode=webui", "--listen", "127.0.0.1", "--port", "9190"}},
		"ninja other port": {`client: ninja, client_address: "http://127.0.0.1:9200", launch: {command: ninja/backend.exe}`, []string{"--mode=webui", "--listen", "127.0.0.1", "--port", "9200"}},
		"own arguments":    {`client: ninja, launch: {command: ninja/backend.exe, arguments: [--quiet]}`, []string{"--quiet"}},
		"other client":     {`launch: {command: ninja/backend.exe}`, nil},
	}
	for name, testCase := range cases {
		loaded, err := loadText(test, strings.Replace(validSettings, "type: local_proxy,", "type: local_proxy, "+testCase.added+",", 1))
		if err != nil {
			test.Fatal(err)
		}
		if launch := loaded.Sources[1].Launch; !filepath.IsAbs(launch.Command) || !slices.Equal(launch.Arguments, testCase.expected) {
			test.Errorf("%s: unexpected launch settings %+v", name, launch)
		}
	}
}

func TestExampleSettingsAreValid(test *testing.T) {
	if _, err := Load(filepath.Join("..", "..", "config.example.yaml")); err != nil {
		test.Fatal(err)
	}
}

func TestLoadRejectsInvalidSettings(test *testing.T) {
	cases := map[string]struct{ original, replacement, expected string }{
		"unknown field":         {"core:", "typo: 1\ncore:", "typo"},
		"same ports":            {"core:", "web_port: 17900\ncore:", "web_port must be"},
		"missing outlets":       {", outlets: [ninja, airport]", "", "outlets is required"},
		"reserved source name":  {"name: airport,", "name: Direct,", "name is reserved"},
		"hyphen in name":        {"name: ninja,", "name: my-ninja,", "letters, digits and underscores"},
		"duplicate source":      {"name: ninja,", "name: airport,", "used more than once"},
		"two subscription ways": {`url: "https://example.com/secret_token"`, `url: "https://example.com/secret_token", path: a.yaml`, "exactly one of"},
		"loop to itself":        {"127.0.0.1:6789", "localhost:17900", "would create a loop"},
		"bad scheme":            {"socks5://", "ftp://", "must start with"},
		"rule injection":        {"[claude.ai]", `["claude.ai,DIRECT"]`, "not a lowercase domain"},
		"duplicate domain":      {"match: [default]", "match: [default, claude.ai]", "already used by service"},
		"no default service":    {"match: [default]", "match: [example.org]", "exactly one service"},
		"unknown policy":        {"policy: sticky", "policy: random", "unknown policy"},
		"unknown outlet":        {"[ninja, airport]", "[missing]", "unknown source"},
		"pattern on client":     {"[ninja, airport]", `["ninja:日本"]`, "needs a source with nodes"},
		"unknown manual outlet": {"[ninja, airport]", "[ninja, airport], manual_only: [missing]", "unknown source"},
		"bad manual pattern":    {"[ninja, airport]", `[ninja, airport], manual_only: ["airport:["]`, "manual_only"},
		"unknown client":        {"type: local_proxy,", "type: local_proxy, client: other,", "unknown client"},
		"remote client":         {"type: local_proxy,", "type: local_proxy, client: ninja, client_address: 'http://192.0.2.1:9190',", "on this computer"},
		"arguments only":        {"type: local_proxy,", "type: local_proxy, launch: {arguments: [--quiet]},", "launch.command is required"},
		"remote launch":         {`endpoint: "socks5://127.0.0.1`, `launch: {command: a.exe}, endpoint: "socks5://192.0.2.1`, "on this computer"},
		"process with path":     {`endpoint: "socks5`, `bypass_processes: ['C:\a.exe'], endpoint: "socks5`, "plain executable names"},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			if !strings.Contains(validSettings, testCase.original) {
				test.Fatalf("test case does not change the settings")
			}
			_, err := loadText(test, strings.Replace(validSettings, testCase.original, testCase.replacement, 1))
			if err == nil || !strings.Contains(err.Error(), testCase.expected) {
				test.Fatalf("expected an error containing %q, got %v", testCase.expected, err)
			}
		})
	}
}

func TestErrorsDoNotRevealSecrets(test *testing.T) {
	replacer := strings.NewReplacer("https://example.com/secret_token", "https://exa mple.com/%zzsecret_token", "socks5://127", "socks5://user:secret_token@%zz127")
	_, err := loadText(test, replacer.Replace(validSettings))
	if err == nil {
		test.Fatal("expected invalid addresses to be rejected")
	}
	if strings.Contains(err.Error(), "secret_token") {
		test.Fatalf("error reveals a secret: %v", err)
	}
}

func TestParseEndpoint(test *testing.T) {
	endpoint, err := ParseEndpoint("socks5://user:pa%40ss@[::1]:1080")
	if err != nil {
		test.Fatal(err)
	}
	expected := Endpoint{Scheme: "socks5", Host: "::1", Port: 1080, Username: "user", Password: "pa@ss"}
	if endpoint != expected || !endpoint.IsLoopback() || endpoint.Address() != "[::1]:1080" {
		test.Fatalf("unexpected endpoint: %+v", endpoint)
	}
}

func TestNinja2AndServiceNames(test *testing.T) {
	config := `sources:
  - {name: ninja, type: local_proxy, client: ninja2, launch: {command: Ninja.exe}}
services:
  - {name: chat gpt, match: [chatgpt.com], outlets: [ninja]}
  - {name: global, match: [default], outlets: [ninja]}`
	loaded, err := loadText(test, config)
	if err != nil {
		test.Fatal(err)
	}
	local := loaded.Sources[0]
	if local.ClientAddress != "http://127.0.0.1:29799" || local.Endpoint != "socks5://127.0.0.1:28797" || len(local.Launch.Arguments) != 0 || local.Exclude == "" {
		test.Fatalf("unexpected defaults: %+v", local)
	}
	for _, name := range []string{"chat  gpt", " chat", "chat ", "chat/gpt", "a\tb"} {
		if IsServiceName(name) {
			test.Errorf("accepted %q", name)
		}
	}
	for _, address := range []string{"http://127.0.0.1:28797", "http://127.0.0.1:28651", "http://127.0.0.1:29799/a", "http://localhost:29799", "http://192.0.2.2:29799"} {
		if _, err := loadText(test, strings.Replace(config, "client: ninja2", "client: ninja2, client_address: "+address, 1)); err == nil {
			test.Errorf("accepted %q", address)
		}
	}
	for _, port := range []int{28651, 28778, 29799} {
		prefs := loaded.Preferences()
		prefs.ListenPort = port
		if _, err := loaded.WithPreferences(prefs); err != ProblemPortOfSource {
			test.Errorf("accepted port %d: %v", port, err)
		}
	}
}
