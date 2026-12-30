package probe

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"sync"
	"time"
)

const (
	// 超过这个时间才应答，用起来已经明显卡顿，要进一步检查
	quickTimeout = 2 * time.Second
	fullTimeout  = 4 * time.Second
)

// Prober 通过本机的检测端口访问检测地址。
type Prober struct {
	targets Targets
	// 复用 TLS 会话可以省去证书传输，长期运行能明显减少检测消耗的代理流量
	sessions tls.ClientSessionCache
}

func NewProber(targets Targets) *Prober {
	return &Prober{targets: targets, sessions: tls.NewLRUClientSessionCache(0)}
}

// Inspect 检测某个端口对应的出口。quickSite 不为空时先只访问它，成功就不再访问其余地址。
func (prober *Prober) Inspect(ctx context.Context, port int, quickSite string) Observation {
	client := prober.newClient(port)
	defer client.CloseIdleConnections()
	if quickSite != "" {
		started := time.Now()
		quickContext, cancel := context.WithTimeout(ctx, quickTimeout)
		defer cancel()
		if canOpen(quickContext, client, quickSite) {
			return Observation{Opened: []string{quickSite}, Duration: time.Since(started)}
		}
	}
	observation := prober.inspectFully(ctx, client)
	if quickSite != "" {
		observation.Duration = quickTimeout
	}
	return observation
}

func (prober *Prober) inspectFully(ctx context.Context, client *http.Client) Observation {
	fullContext, cancel := context.WithTimeout(ctx, fullTimeout)
	defer cancel()
	opened := make([]bool, len(prober.targets.Sites))
	observation := Observation{Complete: true}
	var group sync.WaitGroup
	for i, site := range prober.targets.Sites {
		group.Go(func() { opened[i] = canOpen(fullContext, client, site) })
	}
	group.Go(func() { observation.ExitAddress = queryExitAddress(fullContext, client, prober.targets.ExitURL) })
	group.Wait()
	for i, site := range prober.targets.Sites {
		if opened[i] {
			observation.Opened = append(observation.Opened, site)
		}
	}
	return observation
}

func (prober *Prober) newClient(port int) *http.Client {
	proxy := &url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(port)}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:           http.ProxyURL(proxy),
			TLSClientConfig: &tls.Config{ClientSessionCache: prober.sessions},
			// 端口对应的出口随时会换，复用连接会把结果记到上一个出口头上
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// canOpen 不要求特定的状态码：TLS 证书已经验证过对方身份，能收到应答就说明网站可以访问。
// 5xx 除外，出口连不上目标时 mihomo 会对明文请求返回 502。
func canOpen(ctx context.Context, client *http.Client, site string) bool {
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, site, nil)
	if err != nil {
		return false
	}
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode < http.StatusInternalServerError
}

func queryExitAddress(ctx context.Context, client *http.Client, address string) string {
	exit, err := netip.ParseAddr(queryTrace(ctx, client, address)["ip"])
	if err != nil {
		return ""
	}
	return exit.String()
}

func queryTrace(ctx context.Context, client *http.Client, address string) map[string]string {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil
	}
	response, err := client.Do(request)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	return readTrace(response.Body)
}
