package probe

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestMeasureSpeed(test *testing.T) {
	const quarter = 256 << 10
	var sent atomic.Int64
	finished := make(chan struct{})
	proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		send := func(quarters int, pause time.Duration) {
			for range quarters {
				_, _ = writer.Write(make([]byte, quarter))
				writer.(http.Flusher).Flush()
				time.Sleep(pause)
			}
		}
		switch request.URL.Host {
		case "refused.test":
			writer.WriteHeader(http.StatusTooManyRequests)
			send(4, 0)
		case "tiny.test":
			_, _ = writer.Write(make([]byte, 1000))
		case "accelerating.test":
			// 开头很慢，之后每 50 毫秒 256 KB，约 42 Mbps
			send(4, 200*time.Millisecond)
			send(12, 50*time.Millisecond)
		case "endless.test":
			// 每 250 毫秒 256 KB，约 8.4 Mbps，一直不结束
			for request.Context().Err() == nil {
				send(1, 250*time.Millisecond)
			}
		case "large.test":
			written := 0
			for request.Context().Err() == nil && written < 40<<20 {
				count, err := writer.Write(make([]byte, quarter))
				if written += count; err != nil {
					break
				}
			}
			sent.Store(int64(written))
			close(finished)
		case "short.test":
			send(2, 100*time.Millisecond)
		}
	}))
	test.Cleanup(proxy.Close)
	address, _ := url.Parse(proxy.URL)
	port, _ := strconv.Atoi(address.Port())
	for name, expected := range map[string]struct{ min, max int64 }{
		"refused.test":      {0, 0},
		"tiny.test":         {0, 0},
		"accelerating.test": {25e6, 50e6},
		"endless.test":      {5e6, 10e6},
		"short.test":        {10e6, 60e6},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			speed := NewProber(Targets{SpeedURLs: []string{"http://" + name + "/"}}).MeasureSpeed(test.Context(), port)
			if speed < expected.min || speed > expected.max {
				test.Errorf("unexpected speed %.1f Mbps", float64(speed)/1e6)
			}
		})
	}
	speed := NewProber(Targets{SpeedURLs: []string{"http://refused.test/", "http://large.test/"}}).MeasureSpeed(test.Context(), port)
	// 除了读到的 5 MB，还有一部分留在两边的缓冲区里
	if <-finished; speed <= 0 || sent.Load() > 20<<20 {
		test.Errorf("the second site was not used as expected: %.1f Mbps, %d bytes sent", float64(speed)/1e6, sent.Load())
	}
	if speed := NewProber(Targets{SpeedURLs: []string{"http://any.test/"}}).MeasureSpeed(test.Context(), 1); speed != 0 {
		test.Errorf("a closed port has the speed %d", speed)
	}
}
