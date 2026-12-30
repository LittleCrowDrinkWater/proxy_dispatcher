package app

import (
	"bufio"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

// nodeList 生成一份订阅，每个节点指向一个模拟的客户端。
func nodeList(test *testing.T, nodes map[string]settings.SourceSettings) string {
	test.Helper()
	content := "proxies:\n"
	for name, client := range nodes {
		endpoint, err := settings.ParseEndpoint(client.Endpoint)
		if err != nil {
			test.Fatal(err)
		}
		content += fmt.Sprintf("  - {name: %s, type: http, server: %s, port: %d}\n", name, endpoint.Host, endpoint.Port)
	}
	return content
}

func startSubscription(test *testing.T, content string) (address string, change func(content string)) {
	test.Helper()
	var current atomic.Pointer[string]
	current.Store(&content)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=30")
		_, _ = writer.Write([]byte(*current.Load()))
	}))
	test.Cleanup(server.Close)
	return server.URL + "/sub?token=secret", func(content string) { current.Store(&content) }
}

func TestSourcesAreManagedOnThePage(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	_, client := startFakeClient(test, "client")
	_, first := startFakeClient(test, "first")
	_, second := startFakeClient(test, "second")
	configured.Sources = []settings.SourceSettings{client}
	configured.Services = []settings.ServiceSettings{
		{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"client"}},
		{Name: "other", Match: []string{"other.test"}, Policy: settings.PolicySticky, Outlets: []string{"client"}},
	}
	address, change := startSubscription(test, nodeList(test, map[string]settings.SourceSettings{"日本01": first}))
	stop := startDispatcher(test, configured)
	uses := func(host, client string) func() bool {
		return func() bool { return fetch(test, configured, host) == client }
	}
	find := func(name string) *status.Source {
		sources := fetchStatus(test, configured).Sources
		if index := slices.IndexFunc(sources, func(source status.Source) bool { return source.Name == name }); index >= 0 {
			return &sources[index]
		}
		return nil
	}
	waitUntil(test, "the configured client is used", uses("any.test", "client"))
	stream := exec.Command("curl", "-s", "-N", "-m", "60", "-x", fmt.Sprintf("http://127.0.0.1:%d", configured.ListenPort), "http://any.test/stream")
	output, err := stream.StdoutPipe()
	if err != nil {
		test.Fatal(err)
	}
	if err := stream.Start(); err != nil {
		test.Fatal(err)
	}
	defer func() { _ = stream.Process.Kill(); _ = stream.Wait() }()
	if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "start\n" {
		test.Fatalf("the long request did not start: %q, error %v", line, err)
	}

	body := func(kind, value string, services string) string {
		return fmt.Sprintf(`{"kind":%q,"value":%q,"services":[%s]}`, kind, value, services)
	}
	send(test, configured, http.MethodPut, "sources/CLIENT", body("address", address, `"global"`), http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "sources/airport", body("address", address+"&x", `"missing"`), http.StatusNotFound)
	send(test, configured, http.MethodPut, "sources/airport", body("local_proxy", localAddress(configured.ListenPort), `"global"`), http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "sources/airport", body("links", "https://example.com/", `"global"`), http.StatusUnprocessableEntity)
	// 看起来是节点，但 mihomo 一个都读不懂
	send(test, configured, http.MethodPut, "sources/airport", body("links", "unknown://a@example.com:1", `"global"`), http.StatusUnprocessableEntity)
	if find("airport") != nil || !uses("any.test", "client")() {
		test.Error("a refused source changed something")
	}

	send(test, configured, http.MethodPut, "sources/airport", body("address", address, `"global"`), http.StatusNoContent)
	var connections []status.Connection
	call(test, configured, http.MethodGet, "/api/connections", "", http.StatusOK, &connections)
	if len(connections) != 1 || connections[0].Outlet != "client" {
		test.Errorf("the long request was interrupted: %+v", connections)
	}
	send(test, configured, http.MethodPut, "services/global/outlet", `{"outlet":"airport/日本01"}`, http.StatusNoContent)
	waitUntil(test, "the new node is used", uses("any.test", "first"))
	if answer := fetch(test, configured, "other.test"); answer != "client" {
		test.Errorf("a service that was not chosen uses %q", answer)
	}
	send(test, configured, http.MethodPut, "services/other/outlet", `{"outlet":"airport/日本01"}`, http.StatusConflict)
	airport := find("airport")
	if airport == nil || airport.Kind != "address" || !airport.IsAdded || airport.Usage == nil || airport.Usage.UsedBytes != 3 || airport.UpdatedAt.IsZero() || find("client").IsAdded {
		test.Errorf("unexpected source %+v", airport)
	}

	change("<html>expired</html>")
	send(test, configured, http.MethodPost, "sources/airport/update", "", http.StatusUnprocessableEntity)
	if airport := find("airport"); airport.Failure != string(settings.ProblemNoNodes) || !uses("any.test", "first")() {
		test.Errorf("a failed update changed something: %+v", airport)
	}
	change(nodeList(test, map[string]settings.SourceSettings{"日本01": second, "日本02": first}))
	send(test, configured, http.MethodPost, "sources/airport/update", "", http.StatusNoContent)
	waitUntil(test, "the updated node is used", uses("any.test", "second"))
	if airport := find("airport"); airport.Failure != "" {
		test.Errorf("the failure is still shown: %+v", airport)
	}
	send(test, configured, http.MethodPost, "sources/client/update", "", http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPost, "sources/missing/update", "", http.StatusUnprocessableEntity)

	moved, _ := startSubscription(test, nodeList(test, map[string]settings.SourceSettings{"日本01": first}))
	send(test, configured, http.MethodPut, "sources/airport/value", `{"value":"http://127.0.0.1:1/"}`, http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "sources/client/value", fmt.Sprintf(`{"value":%q}`, moved), http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "sources/airport/value", fmt.Sprintf(`{"value":%q}`, moved), http.StatusNoContent)
	waitUntil(test, "the node of the new address is used", uses("any.test", "first"))
	stop()
	stop = startDispatcher(test, configured)
	waitUntil(test, "the source survives a restart", func() bool { return uses("any.test", "first")() && isOperable(test, configured) })

	send(test, configured, http.MethodDelete, "sources/client", "", http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "services/global/settings", `{"policy":"","scope":{"direct":"never","sources":{"client":{"others":"manual"},"airport":{"others":"automatic"}}}}`, http.StatusNoContent)
	send(test, configured, http.MethodDelete, "sources/airport", "", http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "services/global/settings", `{"policy":"","scope":{"direct":"never","sources":{"client":{"others":"automatic"},"airport":{"others":"automatic"}}}}`, http.StatusNoContent)
	send(test, configured, http.MethodDelete, "sources/airport", "", http.StatusNoContent)
	if find("airport") != nil {
		test.Error("the deleted source is still shown")
	}
	waitUntil(test, "the remaining client is used", uses("any.test", "client"))
	if _, err := os.Stat(filepath.Join(configured.DataDir, "providers", "airport.yaml")); !os.IsNotExist(err) {
		test.Errorf("the nodes were not deleted: %v", err)
	}
	stop()
	for _, name := range []string{"core_config.yaml", "services.json", "core.log"} {
		if content, err := os.ReadFile(filepath.Join(configured.DataDir, name)); err != nil || strings.Contains(string(content), "token=secret") {
			test.Errorf("%s contains the subscription address, %v", name, err)
		}
	}
}

func TestLocalClientIsAddedOnThePage(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(2)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	_, client := startFakeClient(test, "client")
	_, added := startFakeClient(test, "added")
	configured.Sources = []settings.SourceSettings{client}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"client"}}}
	stop := startDispatcher(test, configured)
	defer stop()
	waitUntil(test, "the configured client is used", func() bool { return fetch(test, configured, "any.test") == "client" })
	add := func(endpoint string, expected int) {
		test.Helper()
		send(test, configured, http.MethodPut, "sources/added", fmt.Sprintf(`{"kind":"local_proxy","value":%q,"services":["global"]}`, endpoint), expected)
	}
	add("http://"+localAddress(ports[1]), http.StatusUnprocessableEntity)
	add(added.Endpoint, http.StatusNoContent)
	send(test, configured, http.MethodPut, "services/global/outlet", `{"outlet":"added"}`, http.StatusNoContent)
	waitUntil(test, "the added client is used", func() bool { return fetch(test, configured, "any.test") == "added" })
	// 测试程序自己就是监听端口的程序，它的流量不能再送回去
	saved, err := loadSources(filepath.Join(configured.DataDir, "sources.json"), configured.Sources)
	if err != nil || len(saved.current()) != 1 || len(saved.current()[0].BypassProcesses) != 1 {
		test.Errorf("the program of the client was not recorded: %+v, %v", saved.current(), err)
	}
	send(test, configured, http.MethodDelete, "sources/added", "", http.StatusNoContent)
	waitUntil(test, "the configured client is used again", func() bool { return fetch(test, configured, "any.test") == "client" })
}
