package probe

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"
)

func TestMeasureLoad(test *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Host {
		case "refused.test":
			writer.WriteHeader(http.StatusTooManyRequests)
			return
		case "broken.test":
			writer.Header().Set("Content-Length", "100")
		}
		_, _ = writer.Write([]byte("start"))
		writer.(http.Flusher).Flush()
		switch request.URL.Host {
		case "slow.test":
			time.Sleep(300 * time.Millisecond)
		case "endless.test":
			<-request.Context().Done()
		}
	}))
	test.Cleanup(proxy.Close)
	address, _ := url.Parse(proxy.URL)
	port, _ := strconv.Atoi(address.Port())
	cases := map[string]struct {
		url      string
		min, max time.Duration
	}{
		"fast":                  {"http://fast.test/", time.Millisecond, 250 * time.Millisecond},
		"slow":                  {"http://slow.test/", 250 * time.Millisecond, 2 * time.Second},
		"does not finish":       {"http://endless.test/", loadTimeout, loadTimeout},
		"refused by the server": {"http://refused.test/", 0, 0},
		"interrupted":           {"http://broken.test/", 0, 0},
		"not configured":        {"", 0, 0},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			load := NewProber(Targets{LoadURL: testCase.url}).MeasureLoad(test.Context(), port)
			if load < testCase.min || load > testCase.max {
				test.Errorf("unexpected duration %v", load)
			}
		})
	}
}
