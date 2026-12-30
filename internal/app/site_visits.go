package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/status"
)

const (
	visitTimeout = 8 * time.Second
	visitLimit   = 16
)

// VisitSites 同时访问几个网站，返回各自的耗时和实际使用的出口。
func (dispatcher *Dispatcher) VisitSites(ctx context.Context, addresses []string) ([]status.SiteResult, error) {
	if !dispatcher.isReady() {
		return nil, status.ErrNotReady
	}
	if len(addresses) > visitLimit {
		return nil, fmt.Errorf("%w: more than %d addresses", status.ErrInvalidAddress, visitLimit)
	}
	parsed := make([]*url.URL, len(addresses))
	for i, address := range addresses {
		site, err := url.Parse(address)
		if err != nil || (site.Scheme != "http" && site.Scheme != "https") || site.Hostname() == "" {
			return nil, status.ErrInvalidAddress
		}
		parsed[i] = site
	}
	results := make([]status.SiteResult, len(addresses))
	var group sync.WaitGroup
	for i, address := range addresses {
		group.Go(func() {
			results[i] = dispatcher.visitSite(ctx, parsed[i])
			results[i].Address = address
		})
	}
	group.Wait()
	return results, nil
}

func (dispatcher *Dispatcher) visitSite(ctx context.Context, site *url.URL) status.SiteResult {
	ctx, cancel := context.WithTimeout(ctx, visitTimeout)
	defer cancel()
	var result status.SiteResult
	answer, err := probe.Visit(ctx, dispatcher.settings.ListenPort, site, func(localPort string) {
		result.Route = dispatcher.routeOf(ctx, localPort)
	})
	if err != nil {
		return status.SiteResult{IsTimeout: errors.Is(err, context.DeadlineExceeded)}
	}
	result.StatusCode = answer.StatusCode
	result.DurationMilliseconds = answer.Duration.Milliseconds()
	result.Region = answer.Region
	return result
}

// routeOf 按来源端口找到连接，查不到时返回空结果，不影响访问本身的结论。
func (dispatcher *Dispatcher) routeOf(ctx context.Context, localPort string) status.Route {
	connections, _ := dispatcher.userConnections(ctx)
	for _, connection := range connections {
		if connection.Metadata.SourcePort == localPort {
			return dispatcher.describeRoute(connection)
		}
	}
	return status.Route{}
}
