package probe

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// tracePath 是 Cloudflare 为接入它的网站提供的查询地址，应答里有网站看到的国家或地区。
const tracePath = "/cdn-cgi/trace"

// Visit 经本机代理端口访问一个网站，走的路线与用户的程序相同。
//
// inspect 在收到应答之后、连接关闭之前调用，参数是这条连接的本地端口，用来在 mihomo 中找到它。
func Visit(ctx context.Context, proxyPort int, address *url.URL, inspect func(localPort string)) (Answer, error) {
	var localPort atomic.Pointer[string]
	transport := &http.Transport{
		// 不能用 HTTP 代理：访问明文网站时，mihomo 收到应答就关闭连接，inspect 来不及找到它
		Proxy: http.ProxyURL(&url.URL{Scheme: "socks5", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(proxyPort))}),
		DialContext: func(ctx context.Context, network, proxy string) (net.Conn, error) {
			connection, err := new(net.Dialer).DialContext(ctx, network, proxy)
			if err == nil {
				_, port, _ := net.SplitHostPort(connection.LocalAddr().String())
				localPort.Store(&port)
			}
			return connection, err
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	hasTrace := address.Path == tracePath
	method := http.MethodHead
	if hasTrace {
		method = http.MethodGet
	}
	request, err := http.NewRequestWithContext(ctx, method, address.String(), nil)
	if err != nil {
		return Answer{}, err
	}
	started := time.Now()
	response, err := client.Do(request)
	if err != nil {
		return Answer{}, err
	}
	defer response.Body.Close()
	answer := Answer{StatusCode: response.StatusCode, Duration: time.Since(started)}
	if port := localPort.Load(); port != nil {
		inspect(*port)
	}
	if hasTrace && response.StatusCode == http.StatusOK {
		trace := readTrace(response.Body)
		answer.Region, answer.Address = strings.ToUpper(trace["loc"]), trace["ip"]
	}
	return answer, nil
}
