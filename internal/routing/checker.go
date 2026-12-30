package routing

import (
	"net/netip"
	"net/url"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"proxy_dispatcher/internal/probe"
)

var (
	sitePattern = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]*[a-z0-9_])?\.)+[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

	// 这些地址固定直连，排在页面上的规则之前
	localNetworks = []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("224.0.0.0/4"),
		netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("fe80::/10"), netip.MustParsePrefix("::1/128"),
	}
)

const (
	siteLengthLimit = 253
	// 比这更大的范围几乎等于全部流量，应该改服务的配置
	broadestIPv4 = 8
	broadestIPv6 = 16
)

// Checker 检查规则能不能用，并把用户随手填写的内容改成统一的写法。
//
// mihomo 会忽略写错的规则而不报错，所以必须在保存之前检查。
type Checker struct {
	Services []Service
	// BypassedPrograms 是代理客户端自己的程序，它们固定直连
	BypassedPrograms []string
}

// Check 返回整理后的规则，不能用时返回 Problem。
func (checker Checker) Check(rule Rule) (Rule, error) {
	value, err := checker.normalize(rule.Kind, strings.TrimSpace(rule.Value))
	if err != nil {
		return rule, err
	}
	rule.Value = value
	isClaude := rule.Kind == KindSite && probe.IsRegionLimited(value)
	switch rule.Action {
	case ActionDirect:
		rule.Service = ""
		if isClaude {
			return rule, ProblemRegionUnchecked
		}
	case ActionBlock:
		rule.Service = ""
	case ActionService:
		index := slices.IndexFunc(checker.Services, func(service Service) bool { return service.Name == rule.Service })
		if index < 0 {
			return rule, ProblemTargetUnknown
		}
		if isClaude && !checker.Services[index].CanCarryClaude {
			return rule, ProblemRegionUnchecked
		}
	default:
		return rule, ProblemTargetUnknown
	}
	return rule, nil
}

func (checker Checker) normalize(kind Kind, value string) (string, error) {
	switch kind {
	case KindSite:
		return normalizeSite(value)
	case KindNetwork:
		return normalizeNetwork(value)
	case KindProgram:
		return checker.normalizeProgram(value)
	default:
		return "", ProblemKindUnknown
	}
}

// normalizeSite 接受域名、带通配符的域名，以及从地址栏复制的网址。
func normalizeSite(value string) (string, error) {
	if !strings.Contains(value, "://") {
		value = "http://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", ProblemSiteInvalid
	}
	host := strings.ToLower(parsed.Hostname())
	if _, err := netip.ParseAddr(host); err == nil {
		return "", ProblemSiteIsAddress
	}
	host = strings.TrimLeft(host, "*+.")
	host = strings.TrimSuffix(host, ".")
	if len(host) > siteLengthLimit || !sitePattern.MatchString(host) {
		return "", ProblemSiteInvalid
	}
	return host, nil
}

func normalizeNetwork(value string) (string, error) {
	network, err := netip.ParsePrefix(value)
	if err != nil {
		address, err := netip.ParseAddr(value)
		if err != nil || address.Zone() != "" {
			return "", ProblemNetworkInvalid
		}
		address = address.Unmap()
		network = netip.PrefixFrom(address, address.BitLen())
	}
	if network.Addr().Is4In6() {
		return "", ProblemNetworkInvalid
	}
	network = network.Masked()
	broadest := broadestIPv6
	if network.Addr().Is4() {
		broadest = broadestIPv4
	}
	if network.Bits() < broadest {
		return "", ProblemNetworkTooBroad
	}
	if slices.ContainsFunc(localNetworks, func(local netip.Prefix) bool { return contains(local, network) }) {
		return "", ProblemNetworkLocal
	}
	return network.String(), nil
}

// normalizeProgram 接受文件名，以及从资源管理器复制的带引号的完整路径。
func (checker Checker) normalizeProgram(value string) (string, error) {
	value = strings.Trim(value, `"`)
	value = strings.TrimSpace(value[strings.LastIndexAny(value, `/\`)+1:])
	isForbidden := func(character rune) bool { return character < ' ' || strings.ContainsRune(`,<>:"|?*`, character) }
	if value == "" || len(value) > 255 || strings.ContainsFunc(value, isForbidden) {
		return "", ProblemProgramInvalid
	}
	if runtime.GOOS == "windows" && !strings.Contains(value, ".") {
		value += ".exe"
	}
	if slices.ContainsFunc(checker.BypassedPrograms, func(program string) bool { return strings.EqualFold(program, value) }) {
		return "", ProblemProgramBypassed
	}
	return value, nil
}

func contains(wider, narrower netip.Prefix) bool {
	return wider.Bits() <= narrower.Bits() && wider.Contains(narrower.Addr())
}
