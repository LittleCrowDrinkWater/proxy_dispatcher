package monitor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/schedule"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

const (
	// 备用出口和直连对照每隔几轮才检测一次，减少消耗的代理流量
	thoroughRoundInterval = 4
	searchLimit           = 24
)

var directOutlet = outlet.Outlet{Name: outlet.DirectName, Source: outlet.DirectName, Kind: outlet.KindDirect}

// Monitor 定期检测出口，并为每个服务切换出口。不能并发使用。
type Monitor struct {
	core      Core
	inspector Inspector
	registry  *outlet.Registry
	options   Options
	logger    *slog.Logger
	tracker   *schedule.Tracker
	history   probe.ControlHistory
	coverage  *siteCoverage
	region    directRegion
	services  []*serviceState
	events    []status.Event
	rounds    int
	isOffline bool
	phase     status.Phase
	// hasDelays 表示已经测过一次延迟，可以给候选排序
	hasDelays         bool
	isScreeningForced bool
	reportedAt        time.Time
	now               func() time.Time
	wait              func(ctx context.Context, duration time.Duration) error
}

func New(core Core, inspector Inspector, registry *outlet.Registry, services []settings.ServiceSettings, options Options, logger *slog.Logger) (*Monitor, error) {
	monitor := &Monitor{
		core:      core,
		inspector: inspector,
		registry:  registry,
		options:   options,
		logger:    logger,
		tracker:   schedule.NewTracker(),
		events:    slices.Clone(options.Events),
		coverage:  newSiteCoverage(),
		now:       time.Now,
		wait:      wait,
	}
	for _, service := range services {
		selectors, err := service.Selectors()
		if err != nil {
			return nil, err
		}
		manualSelectors, err := service.ManualSelectors()
		if err != nil {
			return nil, err
		}
		state := newServiceState(service)
		state.selectors, state.manualSelectors = selectors, manualSelectors
		monitor.services = append(monitor.services, state)
	}
	return monitor, nil
}

// Restore 恢复上次运行时的选择，让代理在首轮检测完成前就能使用，也让账号类服务尽量不换出口。
func (monitor *Monitor) Restore(ctx context.Context, saved map[string]Selection) error {
	monitor.refreshCandidates()
	for _, service := range monitor.services {
		if selection := saved[service.name]; service.allows(selection) {
			// 上次可能是在别的网络里选的，确认之前不能沿用
			isPermitted, err := monitor.permits(ctx, service, selection.Outlet)
			if err != nil {
				return err
			}
			if !isPermitted {
				monitor.logger.Info("did not restore outlet", "service", service.name, "outlet", selection.Outlet, "country", monitor.region.country)
				continue
			}
			service.current = selection.Outlet
			service.isPinned = selection.IsPinned
			monitor.logger.Info("restored outlet", "service", service.name, "outlet", service.current)
			monitor.addEvent(status.Event{Kind: status.EventRestored, Service: service.name, To: service.current})
		}
	}
	if err := monitor.Reapply(ctx); err != nil {
		return err
	}
	monitor.phase = status.PhaseChecking
	monitor.publish(0)
	return nil
}

// Reapply 在 mihomo 重新启动后再次应用当前选择。
func (monitor *Monitor) Reapply(ctx context.Context) error {
	for _, service := range monitor.services {
		selected := service.current
		if selected == "" {
			selected = mihomo.RejectOutlet
		}
		err := monitor.core.SelectOutlet(ctx, mihomo.ServiceGroupName(service.name), selected)
		if err != nil && !errors.Is(err, mihomo.ErrOutletNotFound) {
			return fmt.Errorf("select outlet for service %q: %w", service.name, err)
		}
	}
	return nil
}

// CheckEverything 让下一轮重新测延迟并完整检测，不等原定的时间。
func (monitor *Monitor) CheckEverything() {
	monitor.rounds = 0
	monitor.isScreeningForced = true
	monitor.reportedAt = time.Time{}
	monitor.region.checkedAt = time.Time{}
	for _, service := range monitor.services {
		service.futileSearchAt = time.Time{}
	}
}

// Round 执行一轮检测和切换，返回到下一轮的等待时间。
func (monitor *Monitor) Round(ctx context.Context) (time.Duration, error) {
	delay, err := monitor.check(ctx)
	if err == nil {
		monitor.phase = status.PhaseRunning
		monitor.publish(delay)
	}
	return delay, err
}

func (monitor *Monitor) check(ctx context.Context) (time.Duration, error) {
	monitor.refreshCandidates()
	started := monitor.startScreening(ctx)
	defer started.stop()
	if !monitor.hasDelays {
		if err := monitor.finishScreening(started); err != nil {
			return 0, err
		}
		started = nil
	}
	isThorough := monitor.rounds%thoroughRoundInterval == 0 || monitor.needsAttention()
	monitor.rounds++
	previous, startedAt := monitor.currentStatuses(), monitor.now()
	isOnline, err := monitor.inspect(ctx, monitor.inspectionJobs(isThorough))
	if err == nil && isOnline {
		isOnline, err = monitor.recheckFailed(ctx, previous, startedAt)
	}
	if err != nil {
		return 0, err
	}
	if monitor.reportConnectivity(isOnline); !isOnline {
		// 可能只是直连不通，而备用节点还留着之前没有响应的记录，所以仍然要等延迟测完
		return monitor.options.Timing.OfflineDelay, monitor.finishScreening(started)
	}
	if monitor.needsRegionCheck() {
		if err := monitor.checkRegion(ctx); err != nil {
			return 0, err
		}
	}
	for _, service := range monitor.services {
		if err := monitor.settle(ctx, service); err != nil {
			return 0, err
		}
	}
	if started != nil {
		// 先让页面显示切换的结果，延迟可能还要几秒才测完
		monitor.publish(0)
		if err := monitor.finishScreening(started); err != nil {
			return 0, err
		}
	}
	if monitor.needsAttention() {
		return monitor.options.Timing.RetryDelay, nil
	}
	return monitor.options.Timing.Interval, nil
}

func (monitor *Monitor) refreshCandidates() {
	for _, service := range monitor.services {
		service.candidates = monitor.candidatesOf(service)
		// 仍然登记着，只是被用户排除的，由下一次决策换走
		if service.current != "" && !service.hasCandidate(service.current) && !monitor.registry.Has(service.current) {
			monitor.recordDisappeared(service)
		}
	}
}

// needsAttention 表示有服务刚出现异常或还没有出口，需要尽快再检测一次。
func (monitor *Monitor) needsAttention() bool {
	return slices.ContainsFunc(monitor.services, func(service *serviceState) bool {
		if len(service.candidates) == 0 || monitor.hasSearchedInVain(service) {
			return false
		}
		missesSite := service.isDefault && !service.isPinned && monitor.coverage.isMissing(service.current, 1, monitor.now())
		isRegionUnclear := service.isRegionLimited && service.current == outlet.DirectName && monitor.region.failures > 0
		return !service.hasCandidate(service.current) || missesSite || isRegionUnclear || monitor.tracker.Status(service.current).Failures > 0
	})
}

func (monitor *Monitor) hasSearchedInVain(service *serviceState) bool {
	interval := monitor.options.Timing.SearchInterval
	// 当前出口有缺陷但还能用，不急着重新搜索
	if monitor.tracker.Status(service.current).IsUsable(monitor.now()) {
		interval = monitor.options.Timing.ScreenInterval
	}
	return monitor.now().Sub(service.futileSearchAt) < interval
}

func (monitor *Monitor) reportConnectivity(isOnline bool) {
	if isOnline == !monitor.isOffline {
		return
	}
	monitor.isOffline = !isOnline
	if monitor.isOffline {
		monitor.logger.Warn("the network is unreachable, outlets are kept until it recovers")
		monitor.addEvent(status.Event{Kind: status.EventOffline})
		return
	}
	monitor.logger.Info("the network is reachable again")
	monitor.addEvent(status.Event{Kind: status.EventOnline})
}

// inspectionJobs 总是包含各服务当前的出口；完整检测时加上直连对照和备用出口。
func (monitor *Monitor) inspectionJobs(isThorough bool) []inspectionJob {
	control := monitor.history.Current()
	var jobs []inspectionJob
	add := func(target outlet.Outlet) {
		if slices.ContainsFunc(jobs, func(job inspectionJob) bool { return job.target.Name == target.Name }) {
			return
		}
		job := monitor.newJob(target)
		if target.Kind == outlet.KindDirect {
			job.quickSite = ""
			if !isThorough && len(control.Opened) > 0 {
				job.quickSite = control.Opened[0]
			}
		}
		jobs = append(jobs, job)
	}
	if isThorough {
		add(directOutlet)
	}
	for _, service := range monitor.services {
		for _, candidate := range service.candidates {
			if candidate.Name == service.current {
				add(candidate.Outlet)
			}
		}
	}
	if isThorough {
		for _, service := range monitor.services {
			for _, standby := range monitor.standbys(service) {
				add(standby)
			}
		}
	}
	return jobs
}

// newJob 对上次时好时坏的出口总是检查稳定性，否则碰巧成功一次就会恢复为正常。
func (monitor *Monitor) newJob(target outlet.Outlet) inspectionJob {
	quickSite := monitor.coverage.nextSite(target.Name, monitor.history.Current().ProofSites(monitor.options.Sites), monitor.rounds)
	isStrict := monitor.tracker.Status(target.Name).Verdict == probe.VerdictUnstable
	return inspectionJob{target: target, quickSite: quickSite, isStrict: isStrict, isRecheck: monitor.coverage.isKnownMissing(target.Name, quickSite)}
}

// standbys 选出最多两个备用出口，尽量来自不同来源，避免一个来源整体失效时没有可用的备用。
func (monitor *Monitor) standbys(service *serviceState) []outlet.Outlet {
	var ready []outlet.Outlet
	for _, candidate := range schedule.Rank(monitor.stateOf(service)) {
		if candidate.Name != service.current && !monitor.tracker.Status(candidate.Name).IsUnresponsive() {
			ready = append(ready, candidate.Outlet)
		}
	}
	if len(ready) <= 2 {
		return ready
	}
	second := slices.IndexFunc(ready, func(other outlet.Outlet) bool { return other.Source != ready[0].Source })
	return []outlet.Outlet{ready[0], ready[max(second, 1)]}
}

func (monitor *Monitor) stateOf(service *serviceState) schedule.State {
	return schedule.State{
		Policy:              service.policy,
		Sensitivity:         service.sensitivity,
		Current:             service.current,
		IsPinned:            service.isPinned,
		Candidates:          service.candidates,
		Tracker:             monitor.tracker,
		LastSwitch:          service.lastSwitch,
		Now:                 monitor.now(),
		Exhausted:           monitor.hasSearchedInVain(service),
		NeedsEverySite:      service.isDefault,
		IsReordered:         service.isReordered,
		IsDirectUnsupported: service.isRegionLimited && monitor.region.isUnsupported(),
	}
}
