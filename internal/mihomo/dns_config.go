package mihomo

import (
	"fmt"
	"strings"
)

// ForeignDNSServers 用来经过代理查询国外域名，同时询问，使用最先得到的结果。
//
// 不能只用前两家：实测有的节点两家都连不上，每次查询都要等到超时。最后一个是 Quad9 不过滤网站的地址。
var ForeignDNSServers = []string{"https://8.8.8.8/dns-query", "https://1.1.1.1/dns-query", "https://9.9.9.10/dns-query"}

const (
	// 国内网站，以及在国内有服务器的国外网站。后一种经过代理查询会得到国外的地址，
	// 原来直连的更新和下载就会改走代理
	domesticDomains = "geosite:cn,private,google@cn,apple@cn,microsoft@cn,steam@cn"

	// 常见的国外网站按名单识别，不需要知道它们的地址，所以不用查询
	knownForeignRule = "AND,((GEOSITE,geolocation-!cn),(NOT,((OR,((GEOSITE,cn),(GEOSITE,google@cn),(GEOSITE,apple@cn),(GEOSITE,microsoft@cn),(GEOSITE,steam@cn)))))),%s"
)

// 这些域名要返回真实地址：局域网设备、Windows 判断是否联网，以及对时和语音通话使用的协议
var realAddressDomains = []string{
	"*", "+.lan", "+.local", "+.localdomain", "+.home.arpa",
	"+.msftconnecttest.com", "+.msftncsi.com",
	"time.*.com", "time.*.gov", "ntp.*.com", "+.pool.ntp.org", "+.stun.*.*", "+.stun.*.*.*",
}

// buildDNS 返回空时，mihomo 使用系统的 DNS。
//
// 开启 TUN 时，DNS 查询得到的是虚构地址，mihomo 由此知道连接要去的域名，再按规则转发。不能返回真实地址：
// 被污染的域名会得到错误的结果。程序自己加密查询 DNS 时，改从连接的内容里识别域名。
func buildDNS(input ConfigInput) map[string]any {
	if input.Tun == nil && len(input.DirectDNS) == 0 && len(input.ForeignDNS) == 0 {
		return nil
	}
	direct := []string{"system"}
	config := map[string]any{"enable": true, "ipv6": false, "enhanced-mode": "redir-host"}
	if input.Tun != nil {
		direct = []string{"dhcp://" + input.Tun.PhysicalAdapter}
		config["enhanced-mode"] = "fake-ip"
		config["fake-ip-range"] = "198.18.0.1/16"
		config["fake-ip-filter"] = realAddressDomains
	}
	if len(input.DirectDNS) > 0 {
		direct = input.DirectDNS
		config["default-nameserver"] = direct
	}
	config["nameserver"] = direct
	if len(input.ForeignDNS) == 0 {
		return config
	}
	servers := make([]string, 0, len(input.ForeignDNS))
	for _, server := range input.ForeignDNS {
		servers = append(servers, server+"#"+defaultGroup(input.Services))
	}
	config["nameserver"] = servers
	config["direct-nameserver"] = direct
	// 节点的域名也经过代理查询的话，要先连上节点才能知道节点在哪里
	config["proxy-server-nameserver"] = direct
	config["nameserver-policy"] = map[string]any{domesticDomains: direct, strings.Join(realAddressDomains, ","): direct}
	return config
}

func buildKnownForeignRule(services []ServiceGroup) string {
	return fmt.Sprintf(knownForeignRule, defaultGroup(services))
}

// defaultGroup 返回接收其余流量的策略组。
func defaultGroup(services []ServiceGroup) string {
	for _, service := range services {
		if service.IsDefault {
			return ServiceGroupName(service.Name)
		}
	}
	return RejectOutlet
}
