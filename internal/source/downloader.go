package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"proxy_dispatcher/internal/settings"
)

const (
	downloadTimeout = 15 * time.Second
	downloadLimit   = 16 << 20
	// 机场按客户端的名称决定返回哪种格式，这个名称得到的是 mihomo 能完整读取的格式
	subscriptionClient = "clash.meta"
)

// downloader 下载订阅。不交给 mihomo 下载：它在加载配置时下载，期间全部流量都要等着。
//
// 返回的错误不能带有订阅地址，所以不使用 http 包给出的原文。
type downloader struct {
	// entrance 是代理入口，为空时只直连
	entrance string
}

// download 先直连，不行再经过代理：有的机场在国内打不开，有的只允许国内访问。
func (downloader downloader) download(ctx context.Context, address string) (Content, error) {
	routes := []func(*http.Request) (*url.URL, error){nil}
	if downloader.entrance != "" {
		routes = append(routes, http.ProxyURL(&url.URL{Scheme: "http", Host: downloader.entrance}))
	}
	var failure error
	for _, proxy := range routes {
		content, err := request(ctx, address, proxy)
		if err == nil {
			return content, nil
		}
		// 有应答的那次更能说明原因
		if failure == nil || errors.Is(failure, settings.ProblemServerUnreachable) {
			failure = err
		}
	}
	return Content{}, failure
}

func request(ctx context.Context, address string, proxy func(*http.Request) (*url.URL, error)) (Content, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	prepared, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Content{}, settings.ProblemAddressInvalid
	}
	prepared.Header.Set("User-Agent", subscriptionClient)
	transport := &http.Transport{Proxy: proxy, DisableKeepAlives: true}
	response, err := (&http.Client{Transport: transport}).Do(prepared)
	if err != nil {
		return Content{}, settings.ProblemServerUnreachable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Content{}, fmt.Errorf("%w: status %d", settings.ProblemServerRefused, response.StatusCode)
	}
	nodes, err := io.ReadAll(http.MaxBytesReader(nil, response.Body, downloadLimit))
	if _, isTooLarge := errors.AsType[*http.MaxBytesError](err); isTooLarge {
		return Content{}, settings.ProblemNoNodes
	}
	if err != nil {
		return Content{}, settings.ProblemServerUnreachable
	}
	if !hasNodes(nodes) {
		return Content{}, settings.ProblemNoNodes
	}
	return Content{Nodes: nodes, Usage: parseUsage(response.Header.Get("Subscription-Userinfo"))}, nil
}
