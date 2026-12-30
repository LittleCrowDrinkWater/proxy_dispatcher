package probe

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

// loadTimeout 从发起连接算起。更慢的出口按这个用时计算，等下去只会耽误切换
const loadTimeout = 3 * time.Second

// MeasureLoad 返回经出口下载 LoadURL 的用时，不含等待应答头的时间。返回零表示没有测出来，不能说明出口慢。
func (prober *Prober) MeasureLoad(ctx context.Context, port int) time.Duration {
	if prober.targets.LoadURL == "" {
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()
	client := prober.newClient(port)
	defer client.CloseIdleConnections()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, prober.targets.LoadURL, nil)
	if err != nil {
		return 0
	}
	response, err := client.Do(request)
	if errors.Is(err, context.DeadlineExceeded) {
		return loadTimeout
	}
	if err != nil {
		return 0
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 0
	}
	started := time.Now()
	_, err = io.Copy(io.Discard, response.Body)
	if errors.Is(err, context.DeadlineExceeded) {
		return loadTimeout
	}
	if err != nil {
		return 0
	}
	return max(time.Since(started), time.Millisecond)
}
