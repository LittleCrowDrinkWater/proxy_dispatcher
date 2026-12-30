package app

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func TestPageShowsWhatTheCoreIsDoing(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	_, source := startFakeClient(test, "first")
	configured.Sources = []settings.SourceSettings{source}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"first"}}}
	startDispatcher(test, configured)
	waitUntil(test, "the client is used", func() bool { return fetch(test, configured, "any.test") == "first" })

	stream := exec.Command("curl", "-s", "-N", "-m", "30", "-x", fmt.Sprintf("http://127.0.0.1:%d", configured.ListenPort), "http://any.test/stream")
	output, err := stream.StdoutPipe()
	if err != nil {
		test.Fatal(err)
	}
	if err := stream.Start(); err != nil {
		test.Fatal(err)
	}
	if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "start\n" {
		test.Fatalf("the long request did not start: %q, error %v", line, err)
	}
	var connections []status.Connection
	call(test, configured, http.MethodGet, "/api/connections", "", http.StatusOK, &connections)
	// 检测一直在进行，它的连接不能出现在列表里
	if len(connections) != 1 || connections[0].Host != "any.test" || !strings.HasPrefix(connections[0].Process, "curl") || connections[0].Route != (status.Route{Service: "global", Outlet: "first", RuleKind: "Match"}) {
		test.Errorf("unexpected connections %+v", connections)
	}
	var rules []status.Rule
	call(test, configured, http.MethodGet, "/api/rules", "", http.StatusOK, &rules)
	if last := rules[len(rules)-1]; last.Kind != "Match" || last.Service != "global" || last.HitCount < 2 || last.LastHitAt.IsZero() {
		test.Errorf("unexpected default rule %+v", last)
	}
	call(test, configured, http.MethodDelete, "/api/connections", "", http.StatusNoContent, nil)
	if err := stream.Wait(); err == nil {
		test.Error("the request was not interrupted")
	}
	call(test, configured, http.MethodGet, "/api/connections", "", http.StatusOK, &connections)
	if len(connections) != 0 {
		test.Errorf("expected no connections, got %+v", connections)
	}
}

func TestVisitsNameTheRoute(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	_, source := startFakeClient(test, "first")
	configured.Sources = []settings.SourceSettings{source}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Outlets: []string{"first"}}}
	startDispatcher(test, configured)
	waitUntil(test, "the client is used", func() bool { return fetch(test, configured, "any.test") == "first" })
	site := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusTeapot) }))
	test.Cleanup(site.Close)

	var results []status.SiteResult
	call(test, configured, http.MethodPost, "/api/visits", fmt.Sprintf(`{"addresses":[%q,"http://127.0.0.1:1/"]}`, site.URL+"/"), http.StatusOK, &results)
	// 测试进程自己就是代理客户端，它的流量按规则直连
	if len(results) != 2 || results[0].StatusCode != http.StatusTeapot || results[0].Outlet != "direct" || results[0].Service != "" || results[0].RuleKind != "ProcessName" {
		test.Errorf("unexpected results %+v", results)
	}
	if len(results) == 2 && results[1].StatusCode != 0 {
		test.Errorf("a closed port was reported as reachable: %+v", results[1])
	}
	call(test, configured, http.MethodPost, "/api/visits", `{"addresses":["file:///etc/hosts"]}`, http.StatusBadRequest, nil)
	call(test, configured, http.MethodPost, "/api/check", "", http.StatusNoContent, nil)
}

func TestActivityIsRecordedAcrossCoreRestarts(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	startDispatcher(test, configured)
	waitUntil(test, "traffic goes through the client", func() bool {
		return strings.HasPrefix(fetch(test, configured, "before.proxied.test"), "through client")
	})
	crashed := recordedProcessID(configured)
	killCore(test, crashed)
	waitUntil(test, "a new core is running", func() bool {
		current := recordedProcessID(configured)
		return current != 0 && current != crashed
	})
	waitUntil(test, "a request after the restart is logged", func() bool {
		_ = fetch(test, configured, "after.proxied.test")
		return strings.Contains(joinLogs(test, configured), "after.proxied.test")
	})
	logs := joinLogs(test, configured)
	for _, expected := range []string{"before.proxied.test", "core started", "core exited unexpectedly"} {
		if !strings.Contains(logs, expected) {
			test.Errorf("%q is missing in the logs:\n%s", expected, logs)
		}
	}
	if strings.Contains(logs, "probe_slot") {
		test.Error("the logs contain detection requests")
	}
	waitUntil(test, "the new core reports its traffic", func() bool {
		var traffic status.Traffic
		call(test, configured, http.MethodGet, "/api/traffic", "", http.StatusOK, &traffic)
		return len(traffic.Samples) > 0 && traffic.DownloadTotal > 0
	})
}

func joinLogs(test *testing.T, configured *settings.Settings) string {
	test.Helper()
	var entries []status.LogEntry
	call(test, configured, http.MethodGet, "/api/logs", "", http.StatusOK, &entries)
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		lines = append(lines, entry.Text)
	}
	return strings.Join(lines, "\n")
}

func call(test *testing.T, configured *settings.Settings, method, path, body string, expected int, result any) {
	test.Helper()
	request, err := http.NewRequestWithContext(test.Context(), method, fmt.Sprintf("http://127.0.0.1:%d%s", configured.WebPort, path), strings.NewReader(body))
	if err != nil {
		test.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		test.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != expected {
		test.Fatalf("%s %s: expected %d, got %d", method, path, expected, response.StatusCode)
	}
	if result == nil {
		return
	}
	if err := json.NewDecoder(response.Body).Decode(result); err != nil {
		test.Fatalf("%s %s: %v", method, path, err)
	}
}
