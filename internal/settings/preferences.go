package settings

import (
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const (
	firstUserPort = 1024
	lastPort      = 65535
	serverLimit   = 8
)

// 浏览器拒绝打开这些端口上的网页，设成页面端口之后就再也进不来了。名单来自 Fetch 标准，1024 以下的不允许使用，所以没有列出
var browserBlockedPorts = []int{1719, 1720, 1723, 2049, 3659, 4045, 4190, 5060, 5061, 6000, 6566, 6665, 6666, 6667, 6668, 6669, 6679, 6697, 10080}

var serverSchemes = []string{"udp", "tcp", "tls", "https", "quic"}

// Preferences 是可以在页面上修改的设置，修改之后优先于配置文件。
type Preferences struct {
	ListenPort         int      `json:"listen_port"`
	WebPort            int      `json:"web_port"`
	TrayIcon           bool     `json:"tray_icon"`
	ChinaDirect        bool     `json:"china_direct"`
	ForeignDNSViaProxy bool     `json:"foreign_dns_via_proxy"`
	InterfaceName      string   `json:"interface_name"`
	DirectDNS          []string `json:"direct_dns"`
	StrictRoute        bool     `json:"strict_route"`
}

// Preferences 返回这些设置现在的值，修改返回的内容不影响原来的设置。
func (settings *Settings) Preferences() Preferences {
	return Preferences{
		ListenPort:         settings.ListenPort,
		WebPort:            settings.WebPort,
		TrayIcon:           settings.TrayIcon,
		ChinaDirect:        settings.ChinaDirect,
		ForeignDNSViaProxy: settings.ForeignDNSViaProxy,
		InterfaceName:      settings.InterfaceName,
		DirectDNS:          append([]string{}, settings.DirectDNS...),
		StrictRoute:        settings.Tun.StrictRoute,
	}
}

// WithPreferences 返回换用这些值之后的设置，不能使用时返回 Problem。只检查和配置文件不同的部分。
func (settings *Settings) WithPreferences(values Preferences) (*Settings, error) {
	if values.ListenPort == values.WebPort {
		return nil, ProblemPortsEqual
	}
	if values.ListenPort != settings.ListenPort {
		if err := settings.checkPort(values.ListenPort); err != nil {
			return nil, err
		}
	}
	if values.WebPort != settings.WebPort {
		if err := settings.checkPort(values.WebPort); err != nil {
			return nil, err
		}
		if slices.Contains(browserBlockedPorts, values.WebPort) {
			return nil, ProblemWebPortBlocked
		}
	}
	if !slices.Equal(values.DirectDNS, settings.DirectDNS) && !areServers(values.DirectDNS) {
		return nil, ProblemServerInvalid
	}
	changed := *settings
	changed.ListenPort, changed.WebPort = values.ListenPort, values.WebPort
	changed.TrayIcon, changed.ChinaDirect = values.TrayIcon, values.ChinaDirect
	changed.ForeignDNSViaProxy = values.ForeignDNSViaProxy
	changed.InterfaceName, changed.DirectDNS = values.InterfaceName, slices.Clone(values.DirectDNS)
	changed.Tun.StrictRoute = values.StrictRoute
	return &changed, nil
}

func (settings *Settings) checkPort(port int) error {
	if port < firstUserPort || port > lastPort {
		return ProblemPortInvalid
	}
	// 其他客户端现在可能没有运行，只看端口有没有被占用发现不了
	for _, source := range settings.Sources {
		if source.Client == ClientNinja2 && isNinja2Port(port) {
			return ProblemPortOfSource
		}
		for _, address := range []string{source.Endpoint, source.ClientAddress} {
			endpoint, err := ParseEndpoint(address)
			if err == nil && endpoint.IsLoopback() && endpoint.Port == port {
				return ProblemPortOfSource
			}
		}
	}
	return nil
}

func areServers(servers []string) bool {
	return len(servers) <= serverLimit && !slices.ContainsFunc(servers, func(server string) bool { return !isServer(server) })
}

// isServer 只接受 IP 地址：用域名的话，要先有别的 DNS 才能知道它在哪里。端口也要检查，mihomo 会接受超出范围的端口，之后什么域名都查不到。
func isServer(server string) bool {
	host, port := server, ""
	if strings.Contains(server, "://") {
		parsed, err := url.Parse(server)
		if err != nil || !slices.Contains(serverSchemes, parsed.Scheme) {
			return false
		}
		host, port = parsed.Hostname(), parsed.Port()
	} else if withoutPort, separated, err := net.SplitHostPort(server); err == nil {
		host, port = withoutPort, separated
	}
	if port != "" {
		if number, err := strconv.Atoi(port); err != nil || number < 1 || number > lastPort {
			return false
		}
	}
	_, err := netip.ParseAddr(host)
	return err == nil
}
