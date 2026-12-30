package monitor

import (
	"time"

	"proxy_dispatcher/internal/probe"
)

// 查询的就是 Claude 自己的网站，连续失败说明直连打不开它
const regionFailureLimit = 2

// directRegion 记录直连访问 Claude 时，对方看到的国家或地区。
type directRegion struct {
	country   string
	failures  int
	checkedAt time.Time
}

func (region *directRegion) record(country string, now time.Time) {
	region.checkedAt = now
	if country == "" {
		region.failures++
		return
	}
	region.country, region.failures = country, 0
}

// isUnsupported 表示已经确定不能用，正在使用直连的服务要换走。
func (region *directRegion) isUnsupported() bool {
	return region.failures >= regionFailureLimit || (region.country != "" && !probe.IsSupportedCountry(region.country))
}

// isConfirmed 表示最近一次查询证明可以用。结果不明时不能换到直连，否则可能暴露在不支持的地区。
func (region *directRegion) isConfirmed() bool {
	return region.failures == 0 && probe.IsSupportedCountry(region.country)
}
