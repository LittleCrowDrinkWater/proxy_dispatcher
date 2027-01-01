package app

import (
	"context"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"sync"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/status"
)

const (
	privacyCheckTimeout = 15 * time.Second
	addressLimit        = 32
)

// 标准库不把它们算作局域网地址：前一段是 TUN 虚拟网卡使用的，后一段是运营商内部使用的，都不能说明用户在哪里
var internalNetworks = []netip.Prefix{netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("100.64.0.0/10")}

// 应答是几段成对的文字，ip 后面是对方推断的用户地址：DNS 服务商转告了用户的网段时是那个网段，否则是 DNS 服务器自己
var resolverAnswer = regexp.MustCompile(`"ip" "([^"]+)"`)

// CheckPrivacy 收集网站现在能得到的信息。结果里有地址，所以不写进日志。
func (dispatcher *Dispatcher) CheckPrivacy(ctx context.Context) (status.PrivacyReport, error) {
	if !dispatcher.isReady() {
		return status.PrivacyReport{}, status.ErrNotReady
	}
	ctx, cancel := context.WithTimeout(ctx, privacyCheckTimeout)
	defer cancel()
	report := status.PrivacyReport{DNSRoute: dispatcher.dnsRoute(), Location: locationAccess()}
	var group sync.WaitGroup
	group.Go(func() { dispatcher.describeExit(ctx, &report) })
	if report.DNSRoute != status.DNSAtNode {
		group.Go(func() { dispatcher.describeDNS(ctx, &report) })
	}
	group.Wait()
	return report, nil
}

func (dispatcher *Dispatcher) dnsRoute() status.DNSRoute {
	route := dispatcher.publishedDNSRoute.Load()
	if route == nil {
		return status.DNSDirect
	}
	return *route
}

func dnsRouteOf(input mihomo.ConfigInput) status.DNSRoute {
	switch {
	case !input.ChinaDirect:
		return status.DNSAtNode
	case len(input.ForeignDNS) > 0:
		return status.DNSViaProxy
	default:
		return status.DNSDirect
	}
}

func (dispatcher *Dispatcher) describeExit(ctx context.Context, report *status.PrivacyReport) {
	address, err := url.Parse(dispatcher.targets.ExitURL)
	if err != nil {
		return
	}
	answer, err := probe.Visit(ctx, dispatcher.settings.ListenPort, address, func(localPort string) {
		report.Route = dispatcher.routeOf(ctx, localPort)
	})
	if err == nil {
		report.Address, report.Region = answer.Address, answer.Region
	}
}

func (dispatcher *Dispatcher) describeDNS(ctx context.Context, report *status.PrivacyReport) {
	answer, err := dispatcher.controller.QueryText(ctx, dispatcher.targets.ResolverDomain)
	if err != nil {
		report.IsDNSFailing = true
		return
	}
	found := resolverAnswer.FindStringSubmatch(answer)
	if found == nil {
		return
	}
	if regions, err := dispatcher.DescribeAddresses([]string{found[1]}); err == nil {
		report.DNSRegion = regions[0].Region
	}
}

// DescribeAddresses 只查本机的数据库，网页通话功能露出的地址不能再发给别人。没有数据库时地区为空。
func (dispatcher *Dispatcher) DescribeAddresses(addresses []string) ([]status.AddressRegion, error) {
	if len(addresses) > addressLimit {
		return nil, status.ErrInvalidAddress
	}
	described := make([]status.AddressRegion, len(addresses))
	var public []netip.Addr
	var positions []int
	for i, text := range addresses {
		address, err := netip.ParseAddr(text)
		if err != nil {
			return nil, status.ErrInvalidAddress
		}
		address = address.Unmap()
		described[i].IsPrivate = isInternal(address)
		if !described[i].IsPrivate {
			public, positions = append(public, address.WithZone("")), append(positions, i)
		}
	}
	if len(public) == 0 || !dispatcher.ipDatabase.Exists(dispatcher.settings.DataDir) {
		return described, nil
	}
	regions, err := dispatcher.ipDatabase.Regions(dispatcher.settings.DataDir, public)
	if err != nil {
		return nil, err
	}
	for i, region := range regions {
		described[positions[i]].Region = region
	}
	return described, nil
}

func isInternal(address netip.Addr) bool {
	return address.IsPrivate() || address.IsLinkLocalUnicast() || address.IsLoopback() ||
		slices.ContainsFunc(internalNetworks, func(network netip.Prefix) bool { return network.Contains(address) })
}

func locationAccess() status.LocationAccess {
	canUse, err := platform.CanUseLocation()
	switch {
	case err != nil:
		return status.LocationUnsupported
	case canUse:
		return status.LocationOn
	default:
		return status.LocationOff
	}
}
