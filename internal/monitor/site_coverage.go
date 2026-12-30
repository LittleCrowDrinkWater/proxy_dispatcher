package monitor

import (
	"time"

	"proxy_dispatcher/internal/probe"
)

const (
	// 连续两次打不开才算数，一次可能只是抖动
	missingThreshold = 2
	// 超过这个时间没有任何出口打开过，可能是网站自己的问题，不能怪某个出口
	referenceLifetime = 30 * time.Minute
	// 有的节点有意屏蔽视频网站，每轮都去复查会浪费流量。备用出口每 4 轮才检测一次，所以要用 4 的倍数
	missingRecheckRounds = 8
)

// siteCoverage 记录每个出口打不开哪些检测网站。
type siteCoverage struct {
	openedAt map[string]time.Time
	failures map[string]map[string]int
}

func newSiteCoverage() *siteCoverage {
	return &siteCoverage{openedAt: make(map[string]time.Time), failures: make(map[string]map[string]int)}
}

func (coverage *siteCoverage) record(name string, observation probe.Observation, sites []string, now time.Time) {
	for _, site := range observation.Opened {
		coverage.openedAt[site] = now
		delete(coverage.failures[name], site)
	}
	if !observation.Complete || len(observation.Opened) == 0 {
		return
	}
	if coverage.failures[name] == nil {
		coverage.failures[name] = make(map[string]int)
	}
	for _, site := range sites {
		if !observation.HasOpened(site) {
			coverage.failures[name][site]++
		}
	}
}

func (coverage *siteCoverage) isMissing(name string, threshold int, now time.Time) bool {
	for site, failures := range coverage.failures[name] {
		if failures >= threshold && now.Sub(coverage.openedAt[site]) <= referenceLifetime {
			return true
		}
	}
	return false
}

// isKnownMissing 表示已经确认这个出口打不开这个网站。
func (coverage *siteCoverage) isKnownMissing(name, site string) bool {
	return coverage.failures[name][site] >= missingThreshold
}

// confirm 让只失败过一次的网站也算打不开，用于挑选新的出口：宁可换一个候选，也不冒险。
func (coverage *siteCoverage) confirm(name string) {
	for site, failures := range coverage.failures[name] {
		coverage.failures[name][site] = max(failures, missingThreshold)
	}
}

// nextSite 选择这一轮快速检测的网站：先复查刚失败过一次的，其余轮流访问。
func (coverage *siteCoverage) nextSite(name string, proofSites []string, round int) string {
	var usable, missing []string
	for _, site := range proofSites {
		switch failures := coverage.failures[name][site]; {
		case failures >= missingThreshold:
			missing = append(missing, site)
		case failures > 0:
			return site
		default:
			usable = append(usable, site)
		}
	}
	if len(missing) > 0 && (len(usable) == 0 || round%missingRecheckRounds == 0) {
		return missing[round/missingRecheckRounds%len(missing)]
	}
	if len(usable) == 0 {
		return ""
	}
	return usable[round%len(usable)]
}
