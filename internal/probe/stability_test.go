package probe

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// startLossyProxy 启动一个代理，每 period 个请求里有 failures 个失败。
func startLossyProxy(test *testing.T, failures, period int64) int {
	test.Helper()
	var count atomic.Int64
	proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Host, "blocked") || count.Add(1)%period < failures {
			panic(http.ErrAbortHandler)
		}
		writer.WriteHeader(http.StatusNoContent)
	}))
	test.Cleanup(proxy.Close)
	address, err := url.Parse(proxy.URL)
	if err != nil {
		test.Fatal(err)
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		test.Fatal(err)
	}
	return port
}

func TestIsStable(test *testing.T) {
	cases := map[string]struct {
		failures, period int64
		expected         bool
	}{
		"always works":     {0, 1, true},
		"one in ten fails": {1, 10, true},
		"half fail":        {1, 2, false},
		"always fails":     {1, 1, false},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			port := startLossyProxy(test, testCase.failures, testCase.period)
			prober := NewProber(Targets{})
			if isStable := prober.IsStable(test.Context(), port, []string{"http://a.test/", "http://b.test/"}); isStable != testCase.expected {
				test.Errorf("expected %v, got %v", testCase.expected, isStable)
			}
		})
	}
}

func TestIsConnectedNeedsOnlyOneSite(test *testing.T) {
	port := startLossyProxy(test, 0, 1)
	for sites, expected := range map[string]bool{"http://blocked.test/ http://open.test/": true, "http://blocked.test/": false, "": false} {
		prober := NewProber(Targets{DirectSites: strings.Fields(sites)})
		if isConnected := prober.IsConnected(test.Context(), port); isConnected != expected {
			test.Errorf("%q: expected %v, got %v", sites, expected, isConnected)
		}
	}
}
