package app

import (
	"bufio"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

const (
	onlyFirst  = `{"policy":"","scope":{"direct":"never","sources":{"first":{"others":"automatic"},"second":{"others":"never"}}}}`
	onlySecond = `{"policy":"lowest_latency","sensitivity":"stable","scope":{"direct":"never","sources":{"first":{"others":"manual"},"second":{"others":"automatic"}}}}`
	nothing    = `{"policy":"","scope":{"direct":"manual","sources":{"first":{"others":"manual"},"second":{"others":"never"}}}}`
)

func TestServicesAreChangedOnThePage(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	_, firstSource := startFakeClient(test, "first")
	_, secondSource := startFakeClient(test, "second")
	configured.Sources = []settings.SourceSettings{firstSource, secondSource}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"second"}}}
	stop := startDispatcher(test, configured)
	uses := func(host, client string) func() bool {
		return func() bool { return fetch(test, configured, host) == client }
	}
	waitUntil(test, "the second client is used", uses("any.test", "second"))

	send(test, configured, http.MethodPut, "services/global/settings", nothing, http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "services/global/settings", `{"policy":"often"}`, http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "services/other/settings", onlyFirst, http.StatusNotFound)
	send(test, configured, http.MethodPut, "services/global/settings", onlyFirst, http.StatusNoContent)
	waitUntil(test, "the allowed client is used", uses("any.test", "first"))
	send(test, configured, http.MethodPut, "services/global/settings", `{}`, http.StatusNoContent)
	waitUntil(test, "the configured client is used again", uses("any.test", "second"))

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
	send(test, configured, http.MethodPut, "services/GLOBAL", "", http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "services/chat%20gpt", "", http.StatusNoContent)
	send(test, configured, http.MethodPut, "services/chat%20gpt/settings", onlyFirst, http.StatusNoContent)
	send(test, configured, http.MethodPut, "page_rules", `{"kind":"site","value":"chat.test","action":"service","service":"chat gpt"}`, http.StatusNoContent)
	waitUntil(test, "service name with spaces routes traffic", uses("www.chat.test", "first"))
	send(test, configured, http.MethodDelete, "page_rules/site/chat.test", "", http.StatusNoContent)
	send(test, configured, http.MethodDelete, "services/chat%20gpt", "", http.StatusNoContent)
	send(test, configured, http.MethodPut, "services/video", "", http.StatusNoContent)
	send(test, configured, http.MethodPut, "services/video/settings", onlyFirst, http.StatusNoContent)
	send(test, configured, http.MethodPut, "page_rules", `{"kind":"site","value":"video.test","action":"service","service":"video"}`, http.StatusNoContent)
	waitUntil(test, "the added service is used", uses("www.video.test", "first"))
	if answer := fetch(test, configured, "any.test"); answer != "second" {
		test.Errorf("other traffic was moved to %q", answer)
	}
	var connections []status.Connection
	call(test, configured, http.MethodGet, "/api/connections", "", http.StatusOK, &connections)
	if len(connections) != 1 || connections[0].Outlet != "second" {
		test.Errorf("the long request was interrupted or moved: %+v", connections)
	}

	send(test, configured, http.MethodPut, "services/global/name", `{"name":"films"}`, http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "services/video/name", `{"name":"Global"}`, http.StatusUnprocessableEntity)
	send(test, configured, http.MethodPut, "services/music/name", `{"name":"films"}`, http.StatusNotFound)
	send(test, configured, http.MethodPut, "services/video/name", `{"name":"films"}`, http.StatusNoContent)
	if renamed, other := fetch(test, configured, "www.video.test"), fetch(test, configured, "any.test"); renamed != "first" || other != "second" {
		test.Errorf("after renaming, the service was answered by %q and other traffic by %q", renamed, other)
	}

	crashed := recordedProcessID(configured)
	killCore(test, crashed)
	waitUntil(test, "a new core knows the service", func() bool {
		current := recordedProcessID(configured)
		return current != 0 && current != crashed && uses("video.test", "first")()
	})
	stop()
	stop = startDispatcher(test, configured)
	waitUntil(test, "the service survives a restart", func() bool {
		return uses("video.test", "first")() && uses("any.test", "second")() && isOperable(test, configured)
	})
	var described []status.ServiceSettings
	call(test, configured, http.MethodGet, "/api/service_settings", "", http.StatusOK, &described)
	index := slices.IndexFunc(described, func(service status.ServiceSettings) bool { return service.Name == "films" })
	if index != 1 || !described[index].IsAdded || !described[index].IsScopeCustom || described[0].IsAdded || described[0].IsScopeCustom ||
		described[0].Scope.Sources["second"].Others != scope.UseAutomatic || described[0].Scope.Sources["first"].Others != scope.UseNever {
		test.Errorf("unexpected settings %+v", described)
	}

	send(test, configured, http.MethodPut, "services/films/settings", onlySecond, http.StatusNoContent)
	waitUntil(test, "the added service moves", uses("video.test", "second"))
	call(test, configured, http.MethodGet, "/api/service_settings", "", http.StatusOK, &described)
	if described[index].Sensitivity != string(settings.SensitivityLow) || described[0].Sensitivity != string(settings.SensitivityStandard) {
		test.Errorf("unexpected sensitivity %+v", described)
	}
	send(test, configured, http.MethodPut, "services/global/settings", onlyFirst, http.StatusNoContent)
	send(test, configured, http.MethodDelete, "services/global", "", http.StatusUnprocessableEntity)
	send(test, configured, http.MethodDelete, "services/films", "", http.StatusNoContent)
	send(test, configured, http.MethodDelete, "services/films", "", http.StatusNotFound)
	waitUntil(test, "the traffic of the deleted service follows the other rules", uses("video.test", "first"))
	var rules []routing.CheckedRule
	call(test, configured, http.MethodGet, "/api/page_rules", "", http.StatusOK, &rules)
	if len(rules) != 1 || rules[0].Problem != routing.ProblemTargetUnknown {
		test.Errorf("unexpected rules %+v", rules)
	}
	stop()
}

func TestConfiguredServiceIsDeletedAndRestored(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	_, firstSource := startFakeClient(test, "first")
	_, secondSource := startFakeClient(test, "second")
	configured.Sources = []settings.SourceSettings{firstSource, secondSource}
	configured.Services = []settings.ServiceSettings{
		{Name: "work", Match: []string{"work.test"}, Policy: settings.PolicySticky, Outlets: []string{"first"}},
		{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"second"}},
	}
	stop := startDispatcher(test, configured)
	uses := func(client string) func() bool {
		return func() bool { return fetch(test, configured, "work.test") == client && isOperable(test, configured) }
	}
	waitUntil(test, "the service is used", uses("first"))
	send(test, configured, http.MethodPut, "services/work/settings", onlySecond, http.StatusNoContent)
	send(test, configured, http.MethodDelete, "services/work", "", http.StatusNoContent)
	waitUntil(test, "the default service is used", uses("second"))
	stop()
	stop = startDispatcher(test, configured)
	waitUntil(test, "the service stays deleted after a restart", uses("second"))
	snapshot := fetchStatus(test, configured)
	if len(snapshot.Services) != 1 || !slices.Equal(snapshot.RemovedServices, []string{"work"}) {
		test.Errorf("unexpected services %+v, removed %v", snapshot.Services, snapshot.RemovedServices)
	}
	send(test, configured, http.MethodPut, "services/Work", "", http.StatusNoContent)
	waitUntil(test, "the restored service uses its configured client", uses("first"))
	if snapshot := fetchStatus(test, configured); len(snapshot.Services) != 2 || len(snapshot.RemovedServices) != 0 {
		test.Errorf("unexpected services %+v, removed %v", snapshot.Services, snapshot.RemovedServices)
	}
	stop()
}

func TestClaudeRuleStopsWhenItsServiceMayUseDirect(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	_, firstSource := startFakeClient(test, "first")
	_, secondSource := startFakeClient(test, "second")
	configured.Sources = []settings.SourceSettings{firstSource, secondSource}
	configured.Services = []settings.ServiceSettings{
		{Name: "claude", Match: []string{"claude.ai"}, Policy: settings.PolicySticky, Outlets: []string{"first"}},
		{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"second"}},
	}
	startDispatcher(test, configured)
	waitUntil(test, "both clients are used", func() bool {
		return fetch(test, configured, "claude.ai") == "first" && fetch(test, configured, "any.test") == "second"
	})
	send(test, configured, http.MethodPut, "page_rules", `{"kind":"site","value":"claude.ai","action":"service","service":"global"}`, http.StatusNoContent)
	if answer := fetch(test, configured, "claude.ai"); answer != "second" {
		test.Fatalf("the rule has no effect, claude.ai was answered by %q", answer)
	}
	for direct, expected := range map[string]string{"last": "first", "never": "second", "manual": "first"} {
		body := fmt.Sprintf(`{"scope":{"direct":%q,"sources":{"second":{"others":"automatic"}}}}`, direct)
		send(test, configured, http.MethodPut, "services/global/settings", body, http.StatusNoContent)
		if answer := fetch(test, configured, "claude.ai"); answer != expected {
			test.Errorf("direct %s: claude.ai was answered by %q instead of %q", direct, answer, expected)
		}
	}
}

// 规则和出口分两步改变，第二步失败时也不能让 Claude 走没有检查过地区的直连。
func TestClaudeNeverMeetsUncheckedDirectHalfway(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	_, source := startFakeClient(test, "first")
	configured.Sources = []settings.SourceSettings{source}
	configured.Services = []settings.ServiceSettings{
		{Name: "claude", Match: []string{"claude.ai"}, Policy: settings.PolicySticky, Outlets: []string{"first"}},
		{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"first"}},
	}
	startDispatcher(test, configured)
	waitUntil(test, "the client is used", func() bool { return fetch(test, configured, "claude.ai") == "first" })
	send(test, configured, http.MethodPut, "page_rules", `{"kind":"site","value":"claude.ai","action":"service","service":"global"}`, http.StatusNoContent)

	ruleDirectory := filepath.Join(configured.DataDir, mihomo.RuleSetDirectory)
	change := func(policy, direct string, expected int) {
		send(test, configured, http.MethodPut, "services/global/settings", fmt.Sprintf(`{"policy":%q,"scope":{"direct":%q,"sources":{"first":{"others":"automatic"}}}}`, policy, direct), expected)
	}
	expectPolicy := func(expected string) {
		var snapshot status.Snapshot
		call(test, configured, http.MethodGet, "/api/status", "", http.StatusOK, &snapshot)
		if index := slices.IndexFunc(snapshot.Services, func(service status.Service) bool { return service.Name == "global" }); snapshot.Services[index].Policy != expected {
			test.Errorf("the service follows %q instead of %q", snapshot.Services[index].Policy, expected)
		}
	}
	// 规则目录的位置上是一个文件，规则就写不进去
	block := func() {
		if err := errors.Join(os.RemoveAll(ruleDirectory), os.WriteFile(ruleDirectory, nil, 0o600)); err != nil {
			test.Fatal(err)
		}
	}
	block()
	change("lowest_latency", "last", http.StatusInternalServerError)
	expectPolicy("sticky")
	if err := os.Remove(ruleDirectory); err != nil {
		test.Fatal(err)
	}
	change("lowest_latency", "last", http.StatusNoContent)
	expectPolicy("lowest_latency")
	block()
	change("prefer_order", "never", http.StatusInternalServerError)
	expectPolicy("prefer_order")
}
