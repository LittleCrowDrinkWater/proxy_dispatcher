package browserpolicy

import (
	"testing"

	"golang.org/x/sys/windows/registry"

	"proxy_dispatcher/internal/status"
)

const testRoot = `Software\proxy_dispatcher_policy_test`

// newTestPolicies 使用当前用户下的临时位置，测试不能改动真正的浏览器设置。
func newTestPolicies(test *testing.T) Policies {
	test.Helper()
	policies := newPolicies(registry.CURRENT_USER, testRoot)
	remove := func() {
		for _, path := range []string{`\Google\Chrome`, `\Google`, `\Microsoft\Edge`, `\Microsoft`, ``} {
			_ = registry.DeleteKey(registry.CURRENT_USER, testRoot+path)
		}
	}
	remove()
	test.Cleanup(remove)
	return policies
}

func setValue(test *testing.T, item policy, name, value string) {
	test.Helper()
	key, _, err := registry.CreateKey(registry.CURRENT_USER, item.path, registry.SET_VALUE)
	if err != nil {
		test.Fatal(err)
	}
	defer key.Close()
	if err := key.SetStringValue(name, value); err != nil {
		test.Fatal(err)
	}
}

func expectState(test *testing.T, policies Policies, expected status.BrowserProtection) {
	test.Helper()
	if state, err := policies.State(); err != nil || state != expected {
		test.Errorf("expected %q, got %q, %v", expected, state, err)
	}
}

func TestProtectionIsTurnedOnAndOffWithoutLeftovers(test *testing.T) {
	policies := newTestPolicies(test)
	expectState(test, policies, status.BrowserProtectionOff)
	for range 2 {
		if err := policies.apply(true); err != nil {
			test.Fatal(err)
		}
		expectState(test, policies, status.BrowserProtectionOn)
	}
	for range 2 {
		if err := policies.apply(false); err != nil {
			test.Fatal(err)
		}
		expectState(test, policies, status.BrowserProtectionOff)
	}
	for _, item := range policies.items {
		if key, err := registry.OpenKey(registry.CURRENT_USER, item.path, registry.QUERY_VALUE); err == nil {
			key.Close()
			test.Errorf("the empty key %s was left behind", item.path)
		}
	}
}

func TestSettingsOfOthersAreKept(test *testing.T) {
	policies := newTestPolicies(test)
	chrome, edge := policies.items[0], policies.items[1]
	setValue(test, chrome, chrome.name, "default_public_interface_only")
	setValue(test, edge, "HomepageLocation", "https://example.com")
	expectState(test, policies, status.BrowserProtectionManaged)
	if err := policies.apply(true); err != nil {
		test.Fatal(err)
	}
	if value, err := policies.read(edge); err != nil || value != protectedValue {
		test.Errorf("the other browser was not protected: %q, %v", value, err)
	}
	if err := policies.apply(false); err != nil {
		test.Fatal(err)
	}
	if value, err := policies.read(chrome); err != nil || value != "default_public_interface_only" {
		test.Errorf("a setting of somebody else was changed to %q, %v", value, err)
	}
	if value, err := policies.read(policy{path: edge.path, name: "HomepageLocation"}); err != nil || value != "https://example.com" {
		test.Errorf("an unrelated policy was lost: %q, %v", value, err)
	}
}

func TestPartialProtectionIsCompleted(test *testing.T) {
	policies := newTestPolicies(test)
	setValue(test, policies.items[1], policies.items[1].name, protectedValue)
	expectState(test, policies, status.BrowserProtectionOff)
	if err := policies.apply(true); err != nil {
		test.Fatal(err)
	}
	expectState(test, policies, status.BrowserProtectionOn)
}
