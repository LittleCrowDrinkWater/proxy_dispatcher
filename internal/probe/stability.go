package probe

import (
	"context"
	"time"
)

// 失败率一半的出口有 95% 的机会被认出来；失败率一成的有 7% 会误判，要连续两次才会切换，所以影响很小。
const (
	stabilityAttempts = 10
	stabilityFailures = 3

	attemptInterval = 100 * time.Millisecond
	// 应答太慢也算失败，否则慢到没法用的出口会被当成正常
	attemptTimeout = 3 * time.Second
)

// IsStable 多次新建连接访问 sites，判断出口是否时好时坏。sites 应当是刚刚经它打开过的网站，否则分不清是出口还是网站的问题。
func (prober *Prober) IsStable(ctx context.Context, port int, sites []string) bool {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	client := prober.newClient(port)
	defer client.CloseIdleConnections()
	results := make(chan bool, stabilityAttempts)
	for i := range stabilityAttempts {
		go func() {
			select {
			case <-time.After(time.Duration(i) * attemptInterval):
			case <-ctx.Done():
				results <- false
				return
			}
			attemptContext, cancelAttempt := context.WithTimeout(ctx, attemptTimeout)
			defer cancelAttempt()
			results <- canOpen(attemptContext, client, sites[i%len(sites)])
		}()
	}
	successes, failures := 0, 0
	for failures < stabilityFailures && successes <= stabilityAttempts-stabilityFailures {
		if <-results {
			successes++
		} else {
			failures++
		}
	}
	return failures < stabilityFailures
}
