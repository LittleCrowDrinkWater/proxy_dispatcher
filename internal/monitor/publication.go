package monitor

import (
	"slices"
	"time"

	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/status"
)

const eventLimit = 100

func (monitor *Monitor) addEvent(event status.Event) {
	event.At = monitor.now()
	monitor.events = slices.Insert(monitor.events, 0, event)
	if len(monitor.events) > eventLimit {
		monitor.events = monitor.events[:eventLimit]
	}
}

// Publish 让页面马上看到来源的增减和更新，不等下一轮检测。
func (monitor *Monitor) Publish() {
	monitor.publish(0)
}

// publish 把当前状态的副本交给界面。界面在别的协程里读取，不能让它直接访问内部数据。
func (monitor *Monitor) publish(nextCheck time.Duration) {
	now := monitor.now()
	snapshot := status.Snapshot{
		Phase:     monitor.phase,
		UpdatedAt: now,
		IsOffline: monitor.isOffline,
		Control:   monitor.describeControl(),
		Events:    slices.Clone(monitor.events),
	}
	if nextCheck > 0 {
		snapshot.NextCheckAt = now.Add(nextCheck)
	}
	for _, service := range monitor.services {
		described := status.Service{
			Name:         service.name,
			Domains:      service.domains,
			IsDefault:    service.isDefault,
			Policy:       string(service.policy),
			Sensitivity:  string(service.sensitivity),
			Current:      service.current,
			SwitchedAt:   service.lastSwitch,
			IsPinned:     service.isPinned,
			IsReordering: service.isReordered && !service.isPinned,
		}
		for _, candidate := range service.candidates {
			described.Candidates = append(described.Candidates, candidate.Name)
			if candidate.IsManualOnly {
				described.ManualOnly = append(described.ManualOnly, candidate.Name)
			}
		}
		for _, standby := range monitor.standbys(service) {
			described.Standbys = append(described.Standbys, standby.Name)
		}
		snapshot.Services = append(snapshot.Services, described)
	}
	for _, registered := range monitor.registry.All() {
		tracked := monitor.tracker.Status(registered.Name)
		verdict := tracked.Verdict
		if verdict == probe.VerdictHealthy && tracked.IsPartial {
			verdict = probe.VerdictDegraded
		}
		snapshot.Outlets = append(snapshot.Outlets, status.Outlet{
			Name:              registered.Name,
			Label:             registered.Label(),
			Region:            registered.Region(),
			Source:            registered.Source,
			Verdict:           string(verdict),
			CheckedAt:         tracked.CheckedAt,
			HealthySince:      tracked.HealthySince,
			DelayMilliseconds: tracked.Delay.Milliseconds(),
			IsUnresponsive:    tracked.IsUnresponsive(),
			RecentIncidents:   tracked.Incidents(now),
		})
	}
	monitor.options.OnUpdate(snapshot)
}

func (monitor *Monitor) describeControl() status.Control {
	control := monitor.history.Current()
	described := status.Control{IsUsable: control.IsUsable(), OpenedSites: control.Opened, ExitAddress: control.ExitAddress}
	if !control.Complete {
		return described
	}
	for _, site := range monitor.options.Sites {
		if !control.HasOpened(site) {
			described.BlockedSites = append(described.BlockedSites, site)
		}
	}
	return described
}
