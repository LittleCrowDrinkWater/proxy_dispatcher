package probe

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"testing"
)

func TestInspect(test *testing.T) {
	var mutex sync.Mutex
	var requested []string
	// 明文请求会原样发给代理，测试服务器可以直接扮演代理
	proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mutex.Lock()
		requested = append(requested, request.URL.Host)
		mutex.Unlock()
		switch request.URL.Host {
		case "open.test":
			writer.WriteHeader(http.StatusForbidden)
		case "redirect.test":
			http.Redirect(writer, request, "http://broken.test/", http.StatusFound)
		case "exit.test":
			fmt.Fprint(writer, "fl=1\nip=198.51.100.7\nloc=JP\n")
		default:
			writer.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer proxy.Close()
	address, _ := url.Parse(proxy.URL)
	port, _ := strconv.Atoi(address.Port())
	prober := NewProber(Targets{Sites: []string{"http://broken.test/", "http://open.test/", "http://redirect.test/"}, ExitURL: "http://exit.test/trace", CountryURL: "http://exit.test/trace"})

	observation := prober.Inspect(test.Context(), port, "http://broken.test/")
	if !observation.Complete || observation.ExitAddress != "198.51.100.7" || !slices.Equal(observation.Opened, []string{"http://open.test/", "http://redirect.test/"}) {
		test.Errorf("unexpected observation after a failed quick check: %+v", observation)
	}
	requested = nil
	observation = prober.Inspect(test.Context(), port, "http://open.test/")
	if observation.Complete || !observation.HasOpened("http://open.test/") || len(requested) != 1 {
		test.Errorf("a successful quick check must stop there: %+v, requested %v", observation, requested)
	}
	if country := prober.QueryCountry(test.Context(), port); country != "JP" {
		test.Errorf("unexpected country %q", country)
	}
	proxy.Close()
	if country := prober.QueryCountry(test.Context(), port); country != "" {
		test.Errorf("a failed query must not return a country, got %q", country)
	}
	if observation = prober.Inspect(test.Context(), port, ""); observation.IsReachable() {
		test.Errorf("expected nothing to be reachable: %+v", observation)
	}
}

func TestRegionLimit(test *testing.T) {
	for domain, expected := range map[string]bool{"claude.ai": true, "api.anthropic.com": true, "notclaude.ai": false, "claude.ai.example.com": false} {
		if IsRegionLimited(domain) != expected {
			test.Errorf("%s: expected %v", domain, expected)
		}
	}
	for country, expected := range map[string]bool{"SG": true, "JP": true, "CN": false, "HK": false, "": false} {
		if IsSupportedCountry(country) != expected {
			test.Errorf("%q: expected %v", country, expected)
		}
	}
}
