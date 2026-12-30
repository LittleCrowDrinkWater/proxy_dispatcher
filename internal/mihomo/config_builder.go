package mihomo

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/routing"
)

const (
	loopbackAddress = "127.0.0.1"
	RejectOutlet    = "REJECT"
	builtinDirect   = "DIRECT"

	serviceGroupPrefix  = "service_"
	probeSlotPrefix     = "probe_slot_"
	probeListenerPrefix = "probe_listener_"
)

func ServiceGroupName(service string) string {
	return serviceGroupPrefix + service
}

func ProbeSlotName(index int) string {
	return fmt.Sprintf("%s%d", probeSlotPrefix, index)
}

// serviceOfGroup 在策略组不属于任何服务时返回空字符串。
func serviceOfGroup(group string) string {
	service, isService := strings.CutPrefix(group, serviceGroupPrefix)
	if !isService {
		return ""
	}
	return service
}

// publicOutletName 把 mihomo 内置的直连换成本程序登记的名称，对用户来说它们是同一个出口。
func publicOutletName(name string) string {
	if name == builtinDirect {
		return outlet.DirectName
	}
	return name
}

// 不用 GEOIP,LAN 代替：它还包含 127.0.0.1 和 0.0.0.0，有的 DNS 用这两个地址表示屏蔽，那类网站仍然要走代理
var privateNetworks = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}

// BuildConfig 生成 mihomo 的完整配置。
//
// 每个服务组和检测槽位都包含全部出口，具体选用哪个由本程序通过控制接口指定，
// 因此增减候选不需要重启 mihomo。REJECT 排在第一位，确保尚未指定出口时拒绝请求而不是直连。
func BuildConfig(input ConfigInput) map[string]any {
	direct := map[string]any{"name": outlet.DirectName, "type": "direct", "udp": true}
	config := map[string]any{
		"mixed-port":          input.ListenPort,
		"bind-address":        loopbackAddress,
		"allow-lan":           false,
		"mode":                "rule",
		"log-level":           "warning",
		"ipv6":                false,
		"find-process-mode":   "always",
		"external-controller": fmt.Sprintf("%s:%d", loopbackAddress, input.ControllerPort),
		"secret":              input.ControllerSecret,
		"geo-auto-update":     false,
		"profile":             map[string]any{"store-selected": true},
		"tun":                 map[string]any{"enable": false},
	}
	if input.InterfaceName != "" {
		config["interface-name"] = input.InterfaceName
		direct["interface-name"] = input.InterfaceName
	}
	if input.Tun != nil {
		addTun(config, input)
	} else if len(input.DirectDNS) > 0 {
		config["dns"] = map[string]any{
			"enable":             true,
			"ipv6":               false,
			"enhanced-mode":      "redir-host",
			"default-nameserver": input.DirectDNS,
			"nameserver":         input.DirectDNS,
		}
	}
	config["proxies"] = append([]map[string]any{direct}, input.Proxies...)
	if len(input.Providers) > 0 {
		config["proxy-providers"] = input.Providers
	}
	config["proxy-groups"] = buildGroups(input)
	config["listeners"] = buildProbeListeners(input.ProbePorts)
	if len(input.RuleSets) > 0 {
		config["rule-providers"] = buildRuleProviders(input.RuleSets)
	}
	config["rules"] = buildRules(input)
	return config
}

func buildGroups(input ConfigInput) []map[string]any {
	members := []string{RejectOutlet, outlet.DirectName}
	for _, proxy := range input.Proxies {
		members = append(members, proxy["name"].(string))
	}
	newGroup := func(name string) map[string]any {
		group := map[string]any{"name": name, "type": "select", "proxies": members}
		if len(input.Providers) > 0 {
			group["use"] = slices.Sorted(maps.Keys(input.Providers))
		}
		return group
	}
	var groups []map[string]any
	for _, service := range input.Services {
		groups = append(groups, newGroup(ServiceGroupName(service.Name)))
	}
	for i := range input.ProbePorts {
		groups = append(groups, newGroup(ProbeSlotName(i)))
	}
	return groups
}

func buildProbeListeners(ports []int) []map[string]any {
	listeners := make([]map[string]any, 0, len(ports))
	for i, port := range ports {
		listeners = append(listeners, map[string]any{
			"name":   fmt.Sprintf("%s%d", probeListenerPrefix, i),
			"type":   "http",
			"listen": loopbackAddress,
			"port":   port,
			"proxy":  ProbeSlotName(i),
		})
	}
	return listeners
}

func buildRules(input ConfigInput) []string {
	var rules []string
	// 必须排在最前面，否则代理客户端自己的流量会被送回它自己，形成回环
	for _, process := range input.BypassProcesses {
		rules = append(rules, fmt.Sprintf("PROCESS-NAME,%s,%s", process, builtinDirect))
	}
	rules = append(rules, "GEOIP,LAN,"+builtinDirect+",no-resolve")
	for _, set := range input.RuleSets {
		if set.PrecedesConfigured() {
			rules = append(rules, pageRule(set, input.ChinaDirect))
		}
	}
	for _, service := range input.Services {
		for _, domain := range service.Domains {
			rules = append(rules, fmt.Sprintf("DOMAIN-SUFFIX,%s,%s", domain, ServiceGroupName(service.Name)))
		}
	}
	for _, set := range input.RuleSets {
		if !set.PrecedesConfigured() {
			rules = append(rules, pageRule(set, input.ChinaDirect))
		}
	}
	if input.ChinaDirect {
		// 内网域名要解析之后才能识别。后面的规则本来就需要解析，不会增加查询
		for _, network := range privateNetworks {
			rules = append(rules, fmt.Sprintf("IP-CIDR,%s,%s", network, builtinDirect))
		}
		rules = append(rules, "GEOIP,CN,"+builtinDirect)
	}
	for _, service := range input.Services {
		if service.IsDefault {
			rules = append(rules, "MATCH,"+ServiceGroupName(service.Name))
		}
	}
	return rules
}

// pageRule 引用一个规则文件。canResolve 为假时不为了匹配 IP 段去解析域名：没有别的规则需要解析，
// 单为它解析会让每个网站都先查一次本地 DNS。
func pageRule(set routing.RuleSet, canResolve bool) string {
	target := builtinDirect
	switch set.Action {
	case routing.ActionBlock:
		target = RejectOutlet
	case routing.ActionService:
		target = ServiceGroupName(set.Service)
	}
	rule := fmt.Sprintf("RULE-SET,%s,%s", set.Name, target)
	if set.Kind == routing.KindNetwork && !canResolve {
		rule += ",no-resolve"
	}
	return rule
}
