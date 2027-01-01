package source

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"proxy_dispatcher/internal/client"
	"proxy_dispatcher/internal/launcher"
	"proxy_dispatcher/internal/settings"
)

func newLocalProxy(endpoint string, bypass, detected []string, adapterActive bool) *LocalProxySource {
	return &LocalProxySource{
		configured:      settings.SourceSettings{Name: "ninja", Endpoint: endpoint, BypassProcesses: bypass, TunAdapter: "ninja-tun"},
		listProcesses:   func(int) ([]string, error) { return detected, nil },
		adapterIsActive: func(string) bool { return adapterActive },
	}
}

type fakeClient struct {
	ports []client.NodePort
	err   error
	// waits 和 release 只在测试启动过程时使用
	waits   *atomic.Int32
	release chan struct{}
}

func (fake fakeClient) WaitReady(context.Context) error {
	fake.waits.Add(1)
	<-fake.release
	return nil
}

func (fake fakeClient) EndSession(context.Context) error {
	return errors.New("session ended")
}

type fakeLauncher struct {
	state launcher.State
	err   error
}

func (fake *fakeLauncher) Ensure() (launcher.State, error) { return fake.state, fake.err }
func (fake *fakeLauncher) Revive() (launcher.State, error) { return fake.state, fake.err }

func (fake fakeClient) Processes() []string {
	return []string{"inet.exe", "node_core.exe"}
}

func (fake fakeClient) NodePorts(context.Context) ([]client.NodePort, error) {
	return fake.ports, fake.err
}

func TestClientNodesBecomeSeparateOutlets(test *testing.T) {
	local := newLocalProxy("socks5://127.0.0.1:6789", nil, nil, false)
	local.dataDir = test.TempDir()
	local.client = fakeClient{ports: []client.NodePort{{Name: "日本01", Port: 10001}, {Name: "韩国: 01", Port: 10002}}}
	contribution, err := local.Prepare(test.Context())
	if err != nil {
		test.Fatal(err)
	}
	if len(contribution.Proxies) != 0 || !slices.Equal(contribution.BypassProcesses, []string{"inet.exe", "node_core.exe"}) {
		test.Errorf("unexpected contribution: %+v", contribution)
	}
	content, err := os.ReadFile(filepath.Join(local.dataDir, contribution.Provider["path"].(string)))
	if err != nil {
		test.Fatal(err)
	}
	for _, expected := range []string{"name: 日本01", "port: 10002", "'韩国: 01'", "udp: true"} {
		if !strings.Contains(string(content), expected) {
			test.Errorf("provider file misses %q:\n%s", expected, content)
		}
	}
}

func TestClientFallsBackToOneOutlet(test *testing.T) {
	local := newLocalProxy("socks5://127.0.0.1:6789", nil, []string{"inet.exe"}, false)
	local.dataDir = test.TempDir()
	local.client = fakeClient{err: errors.New("interface changed")}
	contribution, err := local.Prepare(test.Context())
	if err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(local.dataDir, contribution.Provider["path"].(string))
	if content, err := os.ReadFile(path); err != nil || !strings.Contains(string(content), "port: 6789") {
		test.Errorf("expected the whole client as one outlet, got %q, error %v", content, err)
	}
	if !strings.Contains(strings.Join(contribution.Warnings, "\n"), "interface changed") {
		test.Errorf("the reason is missing from the warnings: %v", contribution.Warnings)
	}

	local.client = fakeClient{ports: []client.NodePort{{Name: "日本01", Port: 10001}}}
	for i, expected := range []bool{true, false} {
		if hasChanged, err := local.Refresh(test.Context()); err != nil || hasChanged != expected {
			test.Errorf("refresh %d: expected changed %t, got %t, error %v", i, expected, hasChanged, err)
		}
	}
	if content, _ := os.ReadFile(path); strings.Contains(string(content), wholeClientName) || !strings.Contains(string(content), "日本01") {
		test.Errorf("nodes did not replace the whole client: %q", content)
	}
}

func TestLocalProxyAddsDetectedProcessOnce(test *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	defer listener.Close()
	local := newLocalProxy("socks5://user:pass@"+listener.Addr().String(), []string{"ninjadesktop.exe"}, []string{"inet.exe", "NinjaDesktop.exe"}, false)
	contribution, err := local.Prepare(test.Context())
	if err != nil {
		test.Fatal(err)
	}
	if !slices.Equal(contribution.BypassProcesses, []string{"ninjadesktop.exe", "inet.exe"}) {
		test.Errorf("unexpected bypass processes: %v", contribution.BypassProcesses)
	}
	if len(contribution.Warnings) != 0 {
		test.Errorf("unexpected warnings: %v", contribution.Warnings)
	}
	proxy := contribution.Proxies[0]
	if proxy["udp"] != true || proxy["username"] != "user" || proxy["password"] != "pass" {
		test.Errorf("unexpected proxy: %v", proxy)
	}
}

func TestLocalProxyWarnsInsteadOfFailing(test *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	contribution, err := newLocalProxy("http://"+address, nil, nil, true).Prepare(test.Context())
	if err != nil {
		test.Fatal(err)
	}
	warnings := strings.Join(contribution.Warnings, "\n")
	for _, expected := range []string{"not accepting connections", "bypass_processes", "ninja-tun"} {
		if !strings.Contains(warnings, expected) {
			test.Errorf("expected a warning about %q, got %q", expected, warnings)
		}
	}
	if _, exists := contribution.Proxies[0]["udp"]; exists {
		test.Error("an http proxy cannot forward udp")
	}
}

func TestBoundDirectTrafficIsNotReportedAsIntercepted(test *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	defer listener.Close()
	local := newLocalProxy("socks5://"+listener.Addr().String(), nil, []string{"inet.exe"}, true)
	local.directIsBound = true
	contribution, err := local.Prepare(test.Context())
	if err != nil {
		test.Fatal(err)
	}
	if len(contribution.Warnings) != 0 {
		test.Errorf("unexpected warnings: %v", contribution.Warnings)
	}
}

func TestSubscriptionFilesAreCopiedIntoDataDirectory(test *testing.T) {
	dataDir := test.TempDir()
	original := filepath.Join(test.TempDir(), "clash.yaml")
	if err := os.WriteFile(original, []byte("proxies: []\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	cases := map[string]struct {
		configured settings.SourceSettings
		expected   string
	}{
		"from_path":  {settings.SourceSettings{Path: original}, "proxies: []\n"},
		"from_links": {settings.SourceSettings{Links: []string{"trojan://a", "ss://b"}}, "trojan://a\nss://b\n"},
	}
	for name, testCase := range cases {
		testCase.configured.Name = name
		testCase.configured.Type = settings.SourceTypeSubscription
		created, err := New(testCase.configured, Options{DataDir: dataDir})
		if err != nil {
			test.Fatal(err)
		}
		contribution, err := created.Prepare(test.Context())
		if err != nil {
			test.Fatal(err)
		}
		content, err := os.ReadFile(filepath.Join(dataDir, contribution.Provider["path"].(string)))
		if err != nil || string(content) != testCase.expected {
			test.Errorf("%s: unexpected provider file %q, error %v", name, content, err)
		}
	}
}

func newLaunchedProxy(test *testing.T, controlled *fakeClient, started *fakeLauncher) *LocalProxySource {
	test.Helper()
	controlled.waits, controlled.release = new(atomic.Int32), make(chan struct{})
	local := newLocalProxy("socks5://127.0.0.1:6789", nil, nil, false)
	local.dataDir = test.TempDir()
	local.logger = slog.New(slog.NewTextHandler(test.Output(), nil))
	local.configured.Launch.Command = os.Args[0]
	local.client = controlled
	local.launcher = started
	return local
}

func TestPrepareWaitsOnlyForAClientItStarted(test *testing.T) {
	for state, expected := range map[launcher.State]int32{launcher.StateStarted: 1, launcher.StateRunning: 0} {
		controlled := &fakeClient{ports: []client.NodePort{{Name: "日本01", Port: 10001}}}
		local := newLaunchedProxy(test, controlled, &fakeLauncher{state: state})
		close(controlled.release)
		if _, err := local.Prepare(test.Context()); err != nil {
			test.Fatal(err)
		}
		if waits := controlled.waits.Load(); waits != expected || !strings.Contains(string(local.written), "日本01") {
			test.Errorf("%s: waited %d times, nodes %q", state, waits, local.written)
		}
	}
}

func TestClientThatCannotBeStartedIsOnlyAWarning(test *testing.T) {
	local := newLaunchedProxy(test, &fakeClient{err: errors.New("not running")}, &fakeLauncher{err: errors.New("blocked by policy")})
	contribution, err := local.Prepare(test.Context())
	if err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(strings.Join(contribution.Warnings, "\n"), "blocked by policy") {
		test.Errorf("the reason is missing: %v", contribution.Warnings)
	}
	local.configured.Launch.Command = filepath.Join(test.TempDir(), "missing.exe")
	if contribution, _ = local.Prepare(test.Context()); !strings.Contains(strings.Join(contribution.Warnings, "\n"), "missing.exe") {
		test.Errorf("a wrong path must be reported: %v", contribution.Warnings)
	}
}

func TestStoppedClientIsRevivedInTheBackground(test *testing.T) {
	controlled := &fakeClient{ports: []client.NodePort{{Name: "日本01", Port: 10001}}}
	started := &fakeLauncher{state: launcher.StateMissing}
	local := newLaunchedProxy(test, controlled, started)
	for _, state := range []launcher.State{launcher.StateMissing, launcher.StateStarted, launcher.StateRunning} {
		started.state = state
		if _, err := local.Refresh(test.Context()); !errors.Is(err, ErrClientNotReady) {
			test.Fatalf("%s: the old nodes must be kept until the client is ready, got %v", state, err)
		}
	}
	close(controlled.release)
	for deadline := time.Now().Add(5 * time.Second); local.isStarting.Load() && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
	}
	if hasChanged, err := local.Refresh(test.Context()); !hasChanged || err != nil || controlled.waits.Load() != 1 {
		test.Errorf("the nodes were not read again: changed %t, error %v, waited %d times", hasChanged, err, controlled.waits.Load())
	}
}

func TestSessionEndsOnlyForLaunchedClients(test *testing.T) {
	local := newLaunchedProxy(test, &fakeClient{}, &fakeLauncher{state: launcher.StateRunning})
	if err := local.EndSession(test.Context()); err == nil {
		test.Error("the client was not told about the end of the session")
	}
	local.launcher = nil
	if err := local.EndSession(test.Context()); err != nil {
		test.Errorf("a client started by the user must be left alone: %v", err)
	}
}

func TestLaunchChecksThePortThatClosesWithTheClient(test *testing.T) {
	configured := settings.SourceSettings{Endpoint: "socks5://127.0.0.1:6789", ClientAddress: "http://127.0.0.1:9190"}
	for kind, expected := range map[settings.ClientKind]int{"": 6789, settings.ClientNinja: 9190} {
		configured.Client = kind
		if port, err := launchPort(configured); port != expected || err != nil {
			test.Errorf("client %q: expected port %d, got %d, error %v", kind, expected, port, err)
		}
	}
}

func TestNinja2NeverFallsBackToMixedPort(test *testing.T) {
	local := newLocalProxy("socks5://127.0.0.1:28797", nil, nil, false)
	local.configured.Client = settings.ClientNinja2
	local.dataDir = test.TempDir()
	local.client = fakeClient{err: errors.New("unavailable")}
	contribution, err := local.Prepare(test.Context())
	if err != nil || len(contribution.Warnings) == 0 {
		test.Fatalf("prepare: %v, %+v", err, contribution)
	}
	content, err := os.ReadFile(nodeFile(local.dataDir, "ninja"))
	if err != nil || string(content) != string(emptyNodeList) {
		test.Fatalf("expected empty provider: %q, %v", content, err)
	}
	local.client = fakeClient{ports: []client.NodePort{{Name: "test", Port: 28651, Username: "dispatcher", Password: "test"}}}
	if changed, err := local.Refresh(test.Context()); err != nil || !changed {
		test.Fatalf("refresh: %t %v", changed, err)
	}
	content, err = os.ReadFile(nodeFile(local.dataDir, "ninja"))
	if err != nil || !strings.Contains(string(content), "username: dispatcher") || !strings.Contains(string(content), "password: test") {
		test.Errorf("missing node binding: %q", content)
	}
}
