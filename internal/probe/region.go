package probe

import (
	"context"
	"slices"
	"strings"
	"time"
)

// 网页上的手动切换要等查询结束，而它最多等 5 秒
const countryTimeout = 4 * time.Second

var (
	regionLimitedDomains = []string{"claude.ai", "claude.com", "anthropic.com"}
	// 取自 https://www.anthropic.com/supported-countries ，这些国家和地区不在支持名单里
	unsupportedCountries = []string{"AF", "BY", "CN", "CU", "HK", "IR", "KP", "MM", "MO", "RU", "SY", "VE"}
)

// IsRegionLimited 判断域名是否属于 Claude，它只向部分国家和地区开放。
func IsRegionLimited(domain string) bool {
	return slices.ContainsFunc(regionLimitedDomains, func(limited string) bool {
		return domain == limited || strings.HasSuffix(domain, "."+limited)
	})
}

func IsSupportedCountry(country string) bool {
	return country != "" && !IsUnsupportedCountry(country)
}

// IsUnsupportedCountry 在国家不明时返回假。
func IsUnsupportedCountry(country string) bool {
	return slices.Contains(unsupportedCountries, country)
}

func UnsupportedCountries() []string {
	return slices.Clone(unsupportedCountries)
}

// QueryCountry 返回 Claude 看到的国家或地区代码，查询失败时返回空。
func (prober *Prober) QueryCountry(ctx context.Context, port int) string {
	ctx, cancel := context.WithTimeout(ctx, countryTimeout)
	defer cancel()
	client := prober.newClient(port)
	defer client.CloseIdleConnections()
	country := strings.ToUpper(queryTrace(ctx, client, prober.targets.CountryURL)["loc"])
	// XX 表示 Cloudflare 也不知道来自哪里
	if country == "XX" {
		return ""
	}
	return country
}
