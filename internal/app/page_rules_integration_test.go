package app

import (
	"bufio"
	"fmt"
	"net/http"
	"os/exec"
	"slices"
	"testing"

	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func TestPageRulesTakeEffectWithoutInterruptingConnections(test *testing.T) {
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
		{Name: "special", Match: []string{"special.test"}, Policy: settings.PolicySticky, Outlets: []string{"first"}},
		{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"second"}},
		{Name: "office", Match: []string{"office.test"}, Policy: settings.PolicySticky, Outlets: []string{"direct"}},
	}
	stop := startDispatcher(test, configured)
	expect := func(moment string, answers map[string]string) {
		test.Helper()
		for host, expected := range answers {
			if answer := fetch(test, configured, host); answer != expected {
				test.Errorf("%s: %s was answered by %q instead of %q", moment, host, answer, expected)
			}
		}
	}
	waitUntil(test, "both clients are used", func() bool {
		return fetch(test, configured, "special.test") == "first" && fetch(test, configured, "any.test") == "second"
	})
	save := func(rule string, expected int) {
		test.Helper()
		send(test, configured, http.MethodPut, "page_rules", rule, expected)
	}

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

	save(`{"kind":"site","value":"https://Any.test/path","action":"service","service":"special"}`, http.StatusNoContent)
	expect("after moving a site", map[string]string{"any.test": "first", "www.any.test": "first", "other.test": "second"})
	save(`{"kind":"site","value":"narrow.any.test","action":"service","service":"global"}`, http.StatusNoContent)
	expect("after a narrower rule", map[string]string{"any.test": "first", "www.any.test": "first", "narrow.any.test": "second", "deep.narrow.any.test": "second"})
	save(`{"kind":"site","value":"special.test","action":"service","service":"global"}`, http.StatusNoContent)
	expect("after overriding the configuration", map[string]string{"special.test": "second"})
	save(`{"kind":"network","value":"203.0.113.0/24","action":"service","service":"special"}`, http.StatusNoContent)
	expect("after moving a network", map[string]string{"203.0.113.9": "first", "198.51.100.9": "second"})
	save(`{"kind":"program","value":"CURL","action":"service","service":"special"}`, http.StatusNoContent)
	expect("after moving a program", map[string]string{"other.test": "first", "narrow.any.test": "second"})
	var connections []status.Connection
	call(test, configured, http.MethodGet, "/api/connections", "", http.StatusOK, &connections)
	if len(connections) != 1 || connections[0].Outlet != "second" {
		test.Errorf("the long request was interrupted or moved: %+v", connections)
	}

	save(`{"kind":"site","value":"claude.ai","action":"service","service":"office"}`, http.StatusUnprocessableEntity)
	save(`{"kind":"network","value":"10.1.0.0/16","action":"block"}`, http.StatusUnprocessableEntity)
	var rules []status.Rule
	call(test, configured, http.MethodGet, "/api/rules", "", http.StatusOK, &rules)
	isListed := func(expected status.Rule) bool {
		return slices.ContainsFunc(rules, func(rule status.Rule) bool {
			return rule.Kind == expected.Kind && rule.Value == expected.Value && rule.Service == expected.Service && rule.Count == expected.Count && rule.HitCount > 0
		})
	}
	if !isListed(status.Rule{Kind: status.PageRules, Value: "site", Service: "global", Count: 2}) || slices.ContainsFunc(rules, func(rule status.Rule) bool { return rule.Kind == "RuleSet" }) {
		test.Errorf("unexpected rules %+v", rules)
	}

	crashed := recordedProcessID(configured)
	killCore(test, crashed)
	waitUntil(test, "a new core is running", func() bool {
		current := recordedProcessID(configured)
		return current != 0 && current != crashed && fetch(test, configured, "any.test") == "first"
	})
	stop()
	// 规则指向的服务从配置里去掉之后，其他规则照常有效
	configured.Services = slices.Delete(configured.Services, 0, 1)
	startDispatcher(test, configured)
	waitUntil(test, "traffic falls back to the default service", func() bool {
		return fetch(test, configured, "any.test") == "second" && isOperable(test, configured)
	})
	var saved []routing.CheckedRule
	call(test, configured, http.MethodGet, "/api/page_rules", "", http.StatusOK, &saved)
	inactive := 0
	for _, rule := range saved {
		if rule.Problem == routing.ProblemTargetUnknown {
			inactive++
		}
	}
	if len(saved) != 5 || inactive != 3 {
		test.Errorf("unexpected saved rules %+v", saved)
	}

	save(`{"kind":"program","value":"curl.exe","action":"block"}`, http.StatusNoContent)
	if answer := fetch(test, configured, "any.test"); answer == "second" {
		test.Error("a blocked program still has access")
	}
	send(test, configured, http.MethodDelete, "page_rules/program/curl.exe", "", http.StatusNoContent)
	send(test, configured, http.MethodDelete, "page_rules/network/203.0.113.0%2F24", "", http.StatusNoContent)
	expect("after deleting the block", map[string]string{"any.test": "second"})
	call(test, configured, http.MethodGet, "/api/page_rules", "", http.StatusOK, &saved)
	if len(saved) != 3 {
		test.Errorf("unexpected rules after deleting two: %+v", saved)
	}
	send(test, configured, http.MethodDelete, "page_rules", "", http.StatusNoContent)
	call(test, configured, http.MethodGet, "/api/page_rules", "", http.StatusOK, &saved)
	if len(saved) != 0 {
		test.Errorf("rules remain: %+v", saved)
	}
}
