package mihomo

import "proxy_dispatcher/internal/routing"

type ConfigInput struct {
	ListenPort       int
	ControllerPort   int
	ControllerSecret string
	ProbePorts       []int
	InterfaceName    string
	DirectDNS        []string
	// ForeignDNS 为空表示国外域名也用 DirectDNS 查询。需要域名名单，否则分不清哪些是国内网站
	ForeignDNS      []string
	ChinaDirect     bool
	Proxies         []map[string]any
	Providers       map[string]map[string]any
	BypassProcesses []string
	Services        []ServiceGroup
	// RuleSets 是页面上添加的规则，按匹配的先后排列
	RuleSets []routing.RuleSet
	// Tun 为空表示不开启
	Tun *TunInput
}
