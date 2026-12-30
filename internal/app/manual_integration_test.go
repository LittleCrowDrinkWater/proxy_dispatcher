package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
)

func TestOutletCanBeSwitchedFromThePage(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	_, firstSource := startFakeClient(test, "first")
	second, secondSource := startFakeClient(test, "second")
	configured.Sources = []settings.SourceSettings{firstSource, secondSource}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicyPreferOrder, Outlets: []string{"first", "second"}}}
	stop := startDispatcher(test, configured)
	waitUntil(test, "the first client is used", func() bool { return fetch(test, configured, "any.test") == "first" })

	started := time.Now()
	change(test, configured, http.MethodPut, `{"outlet":"second"}`, http.StatusNoContent)
	if answer := fetch(test, configured, "any.test"); answer != "second" {
		test.Errorf("the choice did not take effect at once, got %q", answer)
	}
	if spent := time.Since(started); spent > 3*time.Second {
		test.Errorf("switching took %v", spent)
	}
	change(test, configured, http.MethodPut, `{"outlet":"direct"}`, http.StatusConflict)

	stop()
	startDispatcher(test, configured)
	waitUntil(test, "the pin survives a restart", func() bool {
		return selectedOutlet(configured, "global") == "second" && isShown(test, configured, "second", true)
	})
	second.isBypassing.Store(true)
	waitUntil(test, "a failed pin returns to automatic", func() bool {
		return isShown(test, configured, "first", false)
	})
	second.isBypassing.Store(false)
	change(test, configured, http.MethodPut, `{"outlet":"second"}`, http.StatusNoContent)
	waitUntil(test, "the pinned outlet is healthy again", func() bool { return fetch(test, configured, "any.test") == "second" })
	change(test, configured, http.MethodDelete, "", http.StatusNoContent)
	waitUntil(test, "the preferred client is used again", func() bool { return fetch(test, configured, "any.test") == "first" })
}

func TestSourceOrderCanBeChangedFromThePage(test *testing.T) {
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
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"first", "second"}}}
	stop := startDispatcher(test, configured)
	waitUntil(test, "the first client is used", func() bool { return fetch(test, configured, "any.test") == "first" })
	send(test, configured, http.MethodPut, "source_order", `{"sources":["second"]}`, http.StatusConflict)
	send(test, configured, http.MethodPut, "source_order", `{"sources":["second","first"]}`, http.StatusNoContent)
	waitUntil(test, "the second client is preferred", func() bool { return fetch(test, configured, "any.test") == "second" })

	stop()
	// 忘掉上次的选择，才能看出顺序本身保存下来了
	if err := os.Remove(filepath.Join(configured.DataDir, "selections.json")); err != nil {
		test.Fatal(err)
	}
	startDispatcher(test, configured)
	waitUntil(test, "the order survives a restart", func() bool {
		return selectedOutlet(configured, "global") == "second" && isShown(test, configured, "second", false)
	})
	if shown := fetchStatus(test, configured); !shown.IsSourceOrderCustom || len(shown.Sources) != 2 || shown.Sources[0].Name != "second" {
		test.Errorf("the page shows another order: %+v", shown.Sources)
	}
	send(test, configured, http.MethodPut, "source_order", `{"sources":[]}`, http.StatusNoContent)
	waitUntil(test, "the configured order is used again", func() bool { return fetch(test, configured, "any.test") == "first" })
}

// isShown 在程序还没有准备好、页面上没有服务时返回假。
func isShown(test *testing.T, configured *settings.Settings, outletName string, isPinned bool) bool {
	test.Helper()
	services := fetchStatus(test, configured).Services
	return len(services) == 1 && services[0].Current == outletName && services[0].IsPinned == isPinned
}

func change(test *testing.T, configured *settings.Settings, method, body string, expected int) {
	test.Helper()
	send(test, configured, method, "services/global/outlet", body, expected)
}

func send(test *testing.T, configured *settings.Settings, method, path, body string, expected int) {
	test.Helper()
	request, err := http.NewRequestWithContext(test.Context(), method, fmt.Sprintf("http://127.0.0.1:%d/api/%s", configured.WebPort, path), strings.NewReader(body))
	if err != nil {
		test.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		test.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != expected {
		test.Fatalf("%s %s %s: expected %d, got %d", method, path, body, expected, response.StatusCode)
	}
}
