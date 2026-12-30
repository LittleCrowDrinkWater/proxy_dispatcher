package probe

import (
	"context"
	"io"
	"net/http"
	"time"
)

const (
	speedTimeout = 10 * time.Second
	// speedSize 是一次最多下载多少，用掉的是用户的代理流量
	speedSize = 5_000_000
	// speedWarmUp 是开头不计入速度的部分，这时连接还在逐渐加速
	speedWarmUp = 1 << 20
	// speedMinimum 是至少要收到多少才能算出速度
	speedMinimum = 64 << 10
)

// MeasureSpeed 返回经出口下载的速度，单位是比特每秒。返回零表示没有测出来。
// 到时间还没有下载完也有结果，这样很慢的出口不用等太久。
func (prober *Prober) MeasureSpeed(ctx context.Context, port int) int64 {
	ctx, cancel := context.WithTimeout(ctx, speedTimeout)
	defer cancel()
	client := prober.newClient(port)
	defer client.CloseIdleConnections()
	for _, address := range prober.targets.SpeedURLs {
		if speed := downloadSpeed(ctx, client, address); speed > 0 {
			return speed
		}
	}
	return 0
}

func downloadSpeed(ctx context.Context, client *http.Client, address string) int64 {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0
	}
	response, err := client.Do(request)
	if err != nil {
		return 0
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 0
	}
	content := io.LimitReader(response.Body, speedSize)
	started := time.Now()
	received, _ := io.CopyN(io.Discard, content, speedWarmUp)
	warmedUp := time.Now()
	rest, _ := io.Copy(io.Discard, content)
	switch {
	case rest >= speedWarmUp:
		return bitsPerSecond(rest, time.Since(warmedUp))
	case received+rest >= speedMinimum:
		return bitsPerSecond(received+rest, time.Since(started))
	default:
		return 0
	}
}

func bitsPerSecond(received int64, duration time.Duration) int64 {
	return int64(float64(received*8) / max(duration, time.Millisecond).Seconds())
}
