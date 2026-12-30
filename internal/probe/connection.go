package probe

import (
	"context"
	"time"
)

const connectionTimeout = 3 * time.Second

// IsConnected 判断直连本身通不通，只要打开一个 DirectSites 里的网站就算通。
func (prober *Prober) IsConnected(ctx context.Context, port int) bool {
	ctx, cancel := context.WithTimeout(ctx, connectionTimeout)
	defer cancel()
	client := prober.newClient(port)
	defer client.CloseIdleConnections()
	sites := prober.targets.DirectSites
	results := make(chan bool, len(sites))
	for _, site := range sites {
		go func() { results <- canOpen(ctx, client, site) }()
	}
	for range sites {
		if <-results {
			return true
		}
	}
	return false
}
