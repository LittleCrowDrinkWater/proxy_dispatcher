package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/mihomo/databasetest"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func TestForeignDomainsLeaveThisComputerThroughTheProxy(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	local := startRecordingDNS(test)
	configured.WebPort, configured.ChinaDirect, configured.ForeignDNSViaProxy, configured.DirectDNS = ports[0], true, true, []string{local.address}

	var mutex sync.Mutex
	var tunnels []string
	client := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mutex.Lock()
		tunnels = append(tunnels, request.Host)
		mutex.Unlock()
		answerThroughTunnel(writer, request)
	}))
	test.Cleanup(client.Close)
	hasTunnel := func(target string) bool {
		mutex.Lock()
		defer mutex.Unlock()
		return slices.Contains(tunnels, target)
	}
	configured.Sources = []settings.SourceSettings{{Name: "client", Type: settings.SourceTypeLocalProxy, Endpoint: client.URL}}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"client"}}}

	var isListPublished atomic.Bool
	databases := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.Contains(request.URL.Path, "geosite") && !isListPublished.Load() {
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		databasetest.Handler().ServeHTTP(writer, request)
	}))
	test.Cleanup(databases.Close)
	trace := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("ip=198.51.100.7\nloc=JP\n"))
	}))
	test.Cleanup(trace.Close)
	start := func() (stop func()) {
		dispatcher := newTestDispatcher(test, configured)
		dispatcher.ipDatabase.Address, dispatcher.domainDatabase.Address = databases.URL+"/geoip.metadb", databases.URL+"/geosite.dat"
		dispatcher.databaseRetryDelay = 200 * time.Millisecond
		dispatcher.targets.ExitURL, dispatcher.targets.ResolverDomain = trace.URL+"/cdn-cgi/trace", resolverDomain
		return runDispatcher(test, dispatcher)
	}
	report := func() (report status.PrivacyReport) {
		call(test, configured, http.MethodPost, "/api/privacy_check", "", http.StatusOK, &report)
		return report
	}
	isWorking := func() bool {
		return strings.HasPrefix(fetch(test, configured, "any.test"), "through client") && isOperable(test, configured)
	}

	stop := start()
	waitUntil(test, "the proxy works without the list", isWorking)
	if route := report().DNSRoute; route != status.DNSDirect || !local.hasSeen("any.test") {
		test.Errorf("expected direct queries before the list is available, got %q", route)
	}
	isListPublished.Store(true)
	waitUntil(test, "the list is used", func() bool { return report().DNSRoute == status.DNSViaProxy })

	for _, host := range []string{"new.test", "www." + databasetest.ForeignDomain, "www." + databasetest.DomesticDomain} {
		if answer := fetch(test, configured, host); !strings.HasPrefix(answer, "through client") {
			test.Errorf("%s was answered by %q", host, answer)
		}
	}
	if local.hasSeen("new.test") || local.hasSeen("www."+databasetest.ForeignDomain) {
		test.Error("a foreign domain was sent to the local dns server")
	}
	if !local.hasSeen("www."+databasetest.DomesticDomain) || !hasTunnel("8.8.8.8:443") || !hasTunnel("1.1.1.1:443") || !hasTunnel("9.9.9.10:443") {
		test.Errorf("domestic domains must be resolved directly and the others through the proxy, tunnels %q", tunnels)
	}
	expected := status.PrivacyReport{Address: "198.51.100.7", Region: "JP", DNSRoute: status.DNSViaProxy, DNSRegion: "US"}
	current := report()
	expected.Route, expected.Location = current.Route, current.Location
	if current != expected || current.Outlet != "direct" {
		test.Errorf("unexpected report %+v", current)
	}
	var rules []status.Rule
	call(test, configured, http.MethodGet, "/api/rules", "", http.StatusOK, &rules)
	index := slices.IndexFunc(rules, func(rule status.Rule) bool { return rule.Kind == status.KnownForeignSites })
	if index < 0 || rules[index].Service != "global" || rules[index].HitCount == 0 {
		test.Errorf("unexpected rules %+v", rules)
	}
	var regions []status.AddressRegion
	call(test, configured, http.MethodPost, "/api/address_regions", `{"addresses":["192.168.1.2","1.0.0.1","fe80::1","200.0.0.1","198.18.0.1","::ffff:100.64.0.1"]}`, http.StatusOK, &regions)
	if !slices.Equal(regions, []status.AddressRegion{{IsPrivate: true}, {Region: "JP"}, {IsPrivate: true}, {Region: "US"}, {IsPrivate: true}, {IsPrivate: true}}) {
		test.Errorf("unexpected regions %+v", regions)
	}
	call(test, configured, http.MethodPost, "/api/address_regions", `{"addresses":["example.com"]}`, http.StatusBadRequest, nil)
	stop()

	// 名单损坏时也要能启动，并且重新下载
	for name, content := range map[string][]byte{"damaged": []byte("damaged"), "incomplete": databasetest.IncompleteDomainDatabase()} {
		isListPublished.Store(false)
		list := filepath.Join(configured.DataDir, mihomo.DomainDatabase.Name)
		if err := os.WriteFile(list, content, 0o600); err != nil {
			test.Fatal(err)
		}
		stop = start()
		waitUntil(test, "the proxy works with a list that is "+name, isWorking)
		if route := report().DNSRoute; route != status.DNSDirect {
			test.Errorf("a list that is %s is used, route %q", name, route)
		}
		if _, err := os.Stat(list); err == nil {
			test.Errorf("a list that is %s was kept", name)
		}
		isListPublished.Store(true)
		waitUntil(test, "the list is downloaded again", func() bool { return report().DNSRoute == status.DNSViaProxy })
		stop()
	}
}

// 测试不能创建虚拟网卡，只能确认 mihomo 接受 TUN 和经过代理查询域名的组合。
func TestCoreAcceptsForeignDNSTogetherWithTun(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	for database, content := range map[mihomo.Database][]byte{mihomo.IPDatabase: databasetest.IPDatabase(), mihomo.DomainDatabase: databasetest.DomainDatabase()} {
		if err := os.WriteFile(filepath.Join(configured.DataDir, database.Name), content, 0o600); err != nil {
			test.Fatal(err)
		}
	}
	input := mihomo.ConfigInput{
		ListenPort: configured.ListenPort, Services: []mihomo.ServiceGroup{{Name: "global", IsDefault: true}}, ChinaDirect: true,
		ForeignDNS: mihomo.ForeignDNSServers, Tun: &mihomo.TunInput{PhysicalAdapter: "WLAN", StrictRoute: true},
	}
	content, err := yaml.Marshal(mihomo.BuildConfig(input))
	if err != nil {
		test.Fatal(err)
	}
	options := mihomo.NewProcessOptions(configured.Core.Path, configured.DataDir)
	if err := os.WriteFile(options.ConfigPath, content, 0o600); err != nil {
		test.Fatal(err)
	}
	if err := mihomo.CheckConfig(test.Context(), options); err != nil {
		test.Error(err)
	}
}

func TestFailedLookupsAreReported(test *testing.T) {
	answers := map[string]status.PrivacyReport{
		"":                                     {IsDNSFailing: true},
		`{"Answer":[]}`:                        {},
		`{"Answer":[{"data":"\"ip\" \"a\""}]}`: {},
	}
	for answer, expected := range answers {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			if answer == "" {
				writer.WriteHeader(http.StatusInternalServerError)
			}
			_, _ = writer.Write([]byte(answer))
		}))
		dispatcher := newTestDispatcher(test, &settings.Settings{DataDir: test.TempDir()})
		dispatcher.controller = mihomo.NewController(server.URL, "")
		var report status.PrivacyReport
		dispatcher.describeDNS(test.Context(), &report)
		if report != expected {
			test.Errorf("answer %q: expected %+v, got %+v", answer, expected, report)
		}
		server.Close()
	}
}

func TestBrowserProtectionIsSwitchedOnce(test *testing.T) {
	dispatcher := newTestDispatcher(test, &settings.Settings{DataDir: test.TempDir()})
	policies := &memoryBrowserPolicies{state: status.BrowserProtectionOff}
	dispatcher.browserPolicies = policies
	if err := dispatcher.SetBrowserProtection(true); err != nil {
		test.Fatal(err)
	}
	if state, err := dispatcher.BrowserProtection(); err != nil || state != status.BrowserProtectionOn {
		test.Errorf("unexpected state %q, error %v", state, err)
	}
	dispatcher.browserPolicyChange.Lock()
	if err := dispatcher.SetBrowserProtection(false); err != status.ErrNotReady || policies.state != status.BrowserProtectionOn {
		test.Errorf("a second request must wait for the first permission dialog, got %v", err)
	}
	dispatcher.browserPolicyChange.Unlock()
	policies.err = status.ErrElevationRefused
	if err := dispatcher.SetBrowserProtection(false); err != status.ErrElevationRefused {
		test.Errorf("expected the refusal, got %v", err)
	}
}
