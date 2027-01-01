package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/monitor"
	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

const (
	eventTimeout  = 20 * time.Second
	directAddress = "203.0.113.1"
)

func newIntegrationSettings(test *testing.T) *settings.Settings {
	test.Helper()
	corePath := os.Getenv("MIHOMO_PATH")
	if corePath == "" {
		test.Skip("MIHOMO_PATH is not set")
	}
	upstream := httptest.NewServer(http.HandlerFunc(answerThroughTunnel))
	test.Cleanup(upstream.Close)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	return &settings.Settings{
		ListenPort: ports[0],
		DataDir:    test.TempDir(),
		ProbeSlots: 2,
		Core:       settings.CoreSettings{Path: corePath},
		Sources: []settings.SourceSettings{
			{Name: "client", Type: settings.SourceTypeLocalProxy, Endpoint: upstream.URL},
			{Name: "airport", Type: settings.SourceTypeSubscription, Exclude: "剩余", Links: []string{
				"trojan://password@192.0.2.1:443?sni=a.example#剩余流量",
				"trojan://password@192.0.2.2:443?sni=a.example#日本01",
			}},
		},
		Services: []settings.ServiceSettings{
			{Name: "proxied", Match: []string{"proxied.test"}, Outlets: []string{"client"}},
			{Name: "empty", Match: []string{"empty.test"}, Outlets: []string{"airport:美国"}},
			{Name: "global", Match: []string{settings.DefaultMatch}, Outlets: []string{"airport", "client"}},
		},
	}
}

func answerThroughTunnel(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodConnect {
		writer.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	connection, buffer, err := writer.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer connection.Close()
	_, _ = connection.Write([]byte("HTTP/1.1 200 OK\r\n\r\n"))
	if _, err := http.ReadRequest(buffer.Reader); err != nil {
		return
	}
	body := "through client to " + request.Host
	_, _ = fmt.Fprintf(connection, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
}

// newTestDispatcher 使用本地的检测地址和很短的间隔，不访问外部网络。
func newTestDispatcher(test *testing.T, configured *settings.Settings) *Dispatcher {
	test.Helper()
	exit := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("ip=" + directAddress + "\n"))
	}))
	test.Cleanup(exit.Close)
	test.Cleanup(func() {
		if content, err := os.ReadFile(filepath.Join(configured.DataDir, "core.log")); err == nil && test.Failed() {
			test.Logf("core log:\n%s", content)
		}
	})
	dispatcher := NewDispatcher(configured, slog.New(slog.NewTextHandler(test.Output(), nil)))
	dispatcher.targets = probe.Targets{Sites: []string{"http://blocked.test/", exit.URL + "/open"}, ExitURL: exit.URL + "/trace"}
	dispatcher.screenURL = "http://screen.test/"
	// 测试不能改动正在使用的系统代理
	dispatcher.systemProxy = newTestSystemProxy(&memoryAccess{}, dispatcher.settings)
	dispatcher.autostart = &memoryAutostart{}
	dispatcher.browserPolicies = &memoryBrowserPolicies{state: status.BrowserProtectionOff}
	// 测试不能请求授权，也不能受这台电脑上其他程序的 TUN 影响
	dispatcher.host = &simulatedHost{configured: configured}
	dispatcher.findAdapter = func() (platform.DefaultAdapter, error) { return platform.DefaultAdapter{Name: "WLAN"}, nil }
	dispatcher.isTunUp = func() bool { return true }
	dispatcher.tunResumeDelay = 0
	dispatcher.timing = monitor.Timing{
		Interval: 300 * time.Millisecond, RecheckDelay: 50 * time.Millisecond, RetryDelay: 100 * time.Millisecond, OfflineDelay: 100 * time.Millisecond,
		SampleInterval: time.Second, ScreenInterval: time.Minute, ScreenTimeout: 3 * time.Second, SearchInterval: 500 * time.Millisecond,
	}
	return dispatcher
}

func startDispatcher(test *testing.T, configured *settings.Settings) (stop func()) {
	test.Helper()
	return runDispatcher(test, newTestDispatcher(test, configured))
}

func runDispatcher(test *testing.T, dispatcher *Dispatcher) (stop func()) {
	test.Helper()
	ctx, cancel := context.WithCancel(test.Context())
	finished := make(chan error, 1)
	go func() { finished <- dispatcher.Run(ctx) }()
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		if err := <-finished; err != nil {
			test.Errorf("dispatcher returned an error: %v", err)
		}
	}
	test.Cleanup(stop)
	return stop
}

// 必须用独立进程发请求：测试进程自己就是代理客户端，它的流量按规则会直连。
func fetch(test *testing.T, configured *settings.Settings, host string) string {
	test.Helper()
	output, err := exec.Command("curl", "-sS", "-m", "3", "-w", "\n%{http_code}", "-x", fmt.Sprintf("http://127.0.0.1:%d", configured.ListenPort), "http://"+host+"/").CombinedOutput()
	answer, status, _ := strings.Cut(string(output), "\n")
	if err != nil || status != "200" {
		test.Logf("request to %s failed: %v, %q", host, err, output)
	}
	return answer
}

func waitUntil(test *testing.T, description string, condition func() bool) {
	test.Helper()
	for deadline := time.Now().Add(eventTimeout); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if condition() {
			return
		}
	}
	test.Fatalf("timed out waiting until %s", description)
}

func selectedOutlet(configured *settings.Settings, service string) string {
	content, err := os.ReadFile(filepath.Join(configured.DataDir, "core_config.yaml"))
	if err != nil {
		return ""
	}
	var core struct {
		Address string `yaml:"external-controller"`
		Secret  string `yaml:"secret"`
	}
	if yaml.Unmarshal(content, &core) != nil {
		return ""
	}
	selected, _ := mihomo.NewController("http://"+core.Address, core.Secret).SelectedOutlet(context.Background(), mihomo.ServiceGroupName(service))
	return selected
}

func recordedProcessID(configured *settings.Settings) int {
	content, err := os.ReadFile(filepath.Join(configured.DataDir, "core_process.json"))
	if err != nil {
		return 0
	}
	var record mihomo.ProcessRecord
	_ = json.Unmarshal(content, &record)
	return record.ProcessID
}

func killCore(test *testing.T, processID int) {
	test.Helper()
	process, err := os.FindProcess(processID)
	if err != nil {
		test.Fatal(err)
	}
	if err := process.Kill(); err != nil {
		test.Fatal(err)
	}
}

func TestTrafficFollowsServicesAndSurvivesCoreCrash(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	stop := startDispatcher(test, configured)
	isRouted := func() bool {
		return fetch(test, configured, "www.proxied.test") == "through client to www.proxied.test:80"
	}
	waitUntil(test, "traffic goes through the client", isRouted)
	waitUntil(test, "the default service skips the node that does not respond", func() bool {
		return selectedOutlet(configured, "global") == "client"
	})
	if selected := selectedOutlet(configured, "empty"); selected != mihomo.RejectOutlet {
		test.Errorf("a service without outlets must reject, got %q", selected)
	}
	if answer := fetch(test, configured, "empty.test"); strings.Contains(answer, "through client") {
		test.Errorf("a rejected request reached an outlet: %q", answer)
	}

	crashed := recordedProcessID(configured)
	killCore(test, crashed)
	waitUntil(test, "a new core is running", func() bool {
		current := recordedProcessID(configured)
		return current != 0 && current != crashed
	})
	waitUntil(test, "traffic recovers", isRouted)

	stop()
	if recordedProcessID(configured) != 0 {
		test.Error("the process record was not removed")
	}
	if err := ensurePortIsFree(configured.ListenPort); err != nil {
		test.Errorf("the core is still running: %v", err)
	}
}

func TestSecondInstanceIsRefusedWithoutDisturbingTheFirst(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	startDispatcher(test, configured)
	waitUntil(test, "the first instance is ready", func() bool { return selectedOutlet(configured, "proxied") == "client" })
	before := recordedProcessID(configured)

	second := NewDispatcher(configured, slog.New(slog.DiscardHandler))
	if err := second.Run(test.Context()); err == nil || !strings.Contains(err.Error(), "another instance") {
		test.Errorf("expected the second instance to be refused, got %v", err)
	}
	if err := NewDispatcher(configured, slog.New(slog.DiscardHandler)).Check(test.Context()); err != nil {
		test.Errorf("check must work while another instance is running: %v", err)
	}
	if recordedProcessID(configured) != before || selectedOutlet(configured, "proxied") != "client" {
		test.Error("the first instance was disturbed")
	}
}

func TestLeftoverCoreIsReplaced(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	abandoned := NewDispatcher(configured, slog.New(slog.DiscardHandler))
	if err := abandoned.prepare(test.Context()); err != nil {
		test.Fatal(err)
	}
	if err := abandoned.startCore(test.Context()); err != nil {
		test.Fatal(err)
	}
	leftover := recordedProcessID(configured)
	startDispatcher(test, configured)
	waitUntil(test, "the new instance is ready", func() bool { return selectedOutlet(configured, "proxied") == "client" })
	select {
	case <-abandoned.process.Done():
	default:
		test.Error("the leftover core is still running")
	}
	if recordedProcessID(configured) == leftover {
		test.Error("the process record still points to the leftover core")
	}
}

func TestMissingGeoDatabaseDoesNotPreventStartup(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	configured.ChinaDirect = true
	dispatcher := NewDispatcher(configured, slog.New(slog.NewTextHandler(test.Output(), nil)))
	dispatcher.ipDatabase.Address = "http://127.0.0.1:1/geoip.metadb"
	if err := dispatcher.Check(test.Context()); err != nil {
		test.Fatalf("a failed download must only disable china_direct, got %v", err)
	}
}

func TestOccupiedPortIsReported(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", configured.ListenPort))
	if err != nil {
		test.Fatal(err)
	}
	defer listener.Close()
	err = NewDispatcher(configured, slog.New(slog.DiscardHandler)).Run(test.Context())
	if err == nil || !strings.Contains(err.Error(), "listen_port") {
		test.Fatalf("expected the occupied port to be reported, got %v", err)
	}
}
