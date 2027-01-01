package app

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"proxy_dispatcher/internal/status"
)

func TestUnencryptedRedirectsAreRefused(test *testing.T) {
	request := func(address string) *http.Request {
		created, err := http.NewRequest(http.MethodGet, address, nil)
		if err != nil {
			test.Fatal(err)
		}
		return created
	}
	encrypted, plain := request("https://example.com"), request("http://example.com")
	if refuseDowngrade(plain, []*http.Request{encrypted}) == nil {
		test.Error("a redirect from https to http must be refused")
	}
	if err := refuseDowngrade(encrypted, []*http.Request{encrypted}); err != nil {
		test.Error(err)
	}
}

// 失败之后改用手动更新，再次启动时不应该还说没有成功。
func TestFormerFailureIsIrrelevantAfterUpdatingByHand(test *testing.T) {
	configured, _ := newPortSettings(test)
	if err := os.WriteFile(filepath.Join(configured.DataDir, "update_result.json"), []byte(`{"version":"v1.1.0","reason":"simulated"}`), 0o600); err != nil {
		test.Fatal(err)
	}
	dispatcher := newTestDispatcher(test, configured)
	for version, expected := range map[string]status.UpdateProblem{"v1.0.0": status.UpdateProblemReplacement, "v1.1.0": "", "v1.2.0": ""} {
		dispatcher.installation.Version = version
		if described := dispatcher.describeUpdate(); described.Problem != expected {
			test.Errorf("%s: expected %q, got %+v", version, expected, described)
		}
	}
}
