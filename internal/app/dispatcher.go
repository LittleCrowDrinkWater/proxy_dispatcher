package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"proxy_dispatcher/internal/activity"
	"proxy_dispatcher/internal/elevation"
	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/monitor"
	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/source"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/systemproxy"
)

const (
	geoDatabaseTimeout = 90 * time.Second
	configCheckTimeout = 15 * time.Second
	coreReadyTimeout   = 30 * time.Second
	entranceTimeout    = 5 * time.Second
	nodeLoadTimeout    = 20 * time.Second
	pollInterval       = 200 * time.Millisecond
	stopGrace          = 3 * time.Second
	maxRestartDelay    = 30 * time.Second

	nodeRefreshInterval = time.Minute
	// 读取失败时放慢重试：每次重试都可能让客户端重新打开节点端口，短暂影响它自己的网络
	nodeRefreshBackoff = 5 * time.Minute

	// 只用于给候选排序，用明文请求减少消耗的代理流量
	screenURL = "http://www.gstatic.com/generate_204"
)

// ErrSessionEnding 作为取消 Run 的原因传入，表示正在注销或关机，由本程序启动的客户端也需要收尾。
var ErrSessionEnding = errors.New("the session is ending")

// Dispatcher 负责登记出口、维持 mihomo 运行，并持续为每个服务选择出口。
type Dispatcher struct {
	settings   *settings.Settings
	logger     *slog.Logger
	registry   *outlet.Registry
	geoAddress string
	options    mihomo.ProcessOptions
	controller *mihomo.Controller
	process    coreProcess
	// coreInput 是当前配置的来源，切换 TUN 时据此重新生成
	coreInput mihomo.ConfigInput
	// nodeSources 是节点由 mihomo 加载的来源，启动后才知道有哪些节点
	nodeSources []string
	sources     []source.Source
	refreshAt   map[string]time.Time
	probePorts  []int
	targets     probe.Targets
	screenURL   string
	timing      monitor.Timing
	monitor     *monitor.Monitor
	selections  *selectionStore
	sourceOrder *sourceOrderStore
	services    *serviceStore
	pageRules   *pageRuleStore
	systemProxy *systemproxy.Switch
	tun         *tunSwitch
	// coreChange 保证切换 TUN 和修改设置不会同时进行，它们都要重新启动内核
	coreChange  sync.Mutex
	preferences *preferenceStore
	// stop 结束 Run，并说明原因
	stop context.CancelCauseFunc
	// pagePort 是页面实际使用的端口，没有页面时为零
	pagePort       int
	pageConflict   *status.PortConflict
	listenConflict atomic.Pointer[status.PortConflict]
	host           elevatedHost
	findAdapter    func() (platform.DefaultAdapter, error)
	isTunUp        func() bool
	// tunResumeDelay 是障碍消失后，自动打开 TUN 之前的等待时间
	tunResumeDelay time.Duration
	published      atomic.Pointer[status.Snapshot]
	startedAt      time.Time
	coreVersion    string
	traffic        activity.TrafficHistory
	logs           *activity.LogHistory
	commands       chan command
	// interrupts 用来中断正在进行的检测，让用户操作先执行
	interrupts chan struct{}
	// waiting 是正在等待执行的操作数量
	waiting atomic.Int32
	// suspicions 收到的是用户的连接正在失败的服务
	suspicions chan string
	readOnly   bool
}

// NewDispatcher 使用配置文件里的设置，用户在页面上改过的部分以页面为准。
func NewDispatcher(configured *settings.Settings, logger *slog.Logger) *Dispatcher {
	preferences := loadPreferences(filepath.Join(configured.DataDir, "preferences.json"), configured)
	dispatcher := newDispatcher(preferences.effective, logger)
	dispatcher.preferences = preferences
	return dispatcher
}

func newDispatcher(configured *settings.Settings, logger *slog.Logger) *Dispatcher {
	logs := activity.NewLogHistory()
	// 失败时得到的安装不受支持，页面上会显示 TUN 不可用
	installation, _ := elevation.NewInstallation(configured.DataDir, configured.Core.Path)
	return &Dispatcher{
		settings:       configured,
		logger:         slog.New(slog.NewMultiHandler(logger.Handler(), activity.NewLogHandler(logs))),
		logs:           logs,
		startedAt:      time.Now(),
		registry:       outlet.NewRegistry(),
		geoAddress:     mihomo.GeoDatabaseAddress,
		options:        mihomo.NewProcessOptions(configured.Core.Path, configured.DataDir),
		refreshAt:      make(map[string]time.Time),
		targets:        probe.DefaultTargets(),
		screenURL:      screenURL,
		timing:         monitor.DefaultTiming(),
		systemProxy:    systemproxy.New(localAddress(configured.ListenPort), filepath.Join(configured.DataDir, "system_proxy.json")),
		tun:            newTunSwitch(filepath.Join(configured.DataDir, "tun.json")),
		host:           installation,
		findAdapter:    platform.FindDefaultAdapter,
		isTunUp:        func() bool { return platform.AdapterIsUp(mihomo.TunAdapterName) },
		tunResumeDelay: tunResumeDelay,
		commands:       make(chan command),
		interrupts:     make(chan struct{}, 1),
		suspicions:     make(chan string, 1),
	}
}

// Check 生成 mihomo 配置并让 mihomo 校验，不启动代理。
func (dispatcher *Dispatcher) Check(ctx context.Context) error {
	dispatcher.readOnly = true
	// 使用单独的文件，否则会覆盖正在运行的实例所用的端口和密钥
	dispatcher.options.ConfigPath = filepath.Join(dispatcher.settings.DataDir, "core_config_check.yaml")
	defer os.Remove(dispatcher.options.ConfigPath)
	return dispatcher.prepare(ctx)
}

// Run 一直运行到 ctx 被取消，返回前会结束 mihomo。用户保存了新的设置时返回 errRestartRequested。
func (dispatcher *Dispatcher) Run(ctx context.Context) error {
	ctx, dispatcher.stop = context.WithCancelCause(ctx)
	defer dispatcher.stop(nil)
	if err := dispatcher.run(ctx); err != nil {
		return err
	}
	if cause := context.Cause(ctx); errors.Is(cause, errRestartRequested) {
		return cause
	}
	return nil
}

func (dispatcher *Dispatcher) run(ctx context.Context) error {
	if err := os.MkdirAll(dispatcher.settings.DataDir, 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	// 必须先于清理残留进程，否则会结束另一个实例正在使用的 mihomo
	lock, err := platform.AcquireLock(filepath.Join(dispatcher.settings.DataDir, "instance.lock"))
	if err != nil {
		return fmt.Errorf("another instance is using %s: %w", dispatcher.settings.DataDir, err)
	}
	defer lock.Close()
	// 最后才移除图标：关机时任务栏可能不再应答，不能耽误其他收尾工作
	hideTrayIcon := func() {}
	defer func() { hideTrayIcon() }()
	// 启动中途失败时也要恢复上次异常退出留下的系统代理
	defer func() { dispatcher.cleanUp(errors.Is(context.Cause(ctx), ErrSessionEnding)) }()
	if err := dispatcher.systemProxy.Load(); err != nil {
		return err
	}
	if err := dispatcher.tun.load(); err != nil {
		return err
	}
	// 普通权限结束不了提权运行的 mihomo，必须先通过宿主结束它
	hostStopped, err := elevation.StopLeftover(dispatcher.settings.DataDir)
	if err != nil {
		return err
	}
	stopped, err := mihomo.StopLeftover(dispatcher.options.RecordPath)
	if err != nil {
		return err
	}
	if hostStopped || stopped {
		dispatcher.logger.Info("stopped the core left by the previous run")
	}
	if failure := dispatcher.preferences.failure; failure != nil {
		dispatcher.logger.Warn("some settings are not used", "reason", failure)
	}
	// 读取来源可能需要几十秒，先打开页面，让用户知道正在启动
	pageAddress, stopWeb := dispatcher.startWeb(ctx)
	defer stopWeb()
	hideTrayIcon = dispatcher.showTrayIcon(pageAddress)
	if err := dispatcher.waitForListenPort(ctx); err != nil {
		return ignoreCancellation(ctx, err)
	}
	if err := dispatcher.prepare(ctx); err != nil {
		return ignoreCancellation(ctx, err)
	}
	if err := dispatcher.startCoreOrFallBack(ctx); err != nil {
		return ignoreCancellation(ctx, err)
	}
	recordingContext, stopRecording := context.WithCancel(ctx)
	defer stopRecording()
	dispatcher.recordActivity(recordingContext)
	if err := dispatcher.loadNodes(ctx); err != nil {
		return ignoreCancellation(ctx, err)
	}
	if err := dispatcher.startMonitor(ctx); err != nil {
		return ignoreCancellation(ctx, err)
	}
	return dispatcher.supervise(ctx)
}

func (dispatcher *Dispatcher) prepare(ctx context.Context) error {
	if err := os.MkdirAll(dispatcher.settings.DataDir, 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	input, err := dispatcher.collectSources(ctx)
	if err != nil {
		return err
	}
	// 用户可能把端口设在自动分配的范围里，此时它还没有打开
	issuedPorts.Store(dispatcher.settings.ListenPort, struct{}{})
	issuedPorts.Store(dispatcher.settings.WebPort, struct{}{})
	ports, err := allocatePorts(dispatcher.settings.ProbeSlots + 1)
	if err != nil {
		return err
	}
	input.ControllerPort = ports[0]
	input.ProbePorts = ports[1:]
	dispatcher.probePorts = input.ProbePorts
	input.ControllerSecret = rand.Text()
	dispatcher.controller = mihomo.NewController(fmt.Sprintf("http://127.0.0.1:%d", input.ControllerPort), input.ControllerSecret)

	if dispatcher.services, err = loadServices(filepath.Join(dispatcher.settings.DataDir, "services.json"), dispatcher.settings); err != nil {
		return err
	}
	if dispatcher.services.damagedCopy != "" {
		dispatcher.logger.Warn("the service settings are damaged and were ignored", "copy", dispatcher.services.damagedCopy)
	}
	services, err := dispatcher.services.routingServices()
	if err != nil {
		return err
	}
	checker := routing.Checker{Services: services, BypassedPrograms: input.BypassProcesses}
	if dispatcher.pageRules, err = loadPageRules(dispatcher.settings.DataDir, checker); err != nil {
		return err
	}
	if dispatcher.pageRules.damagedCopy != "" {
		dispatcher.logger.Warn("the page rules are damaged and were ignored", "copy", dispatcher.pageRules.damagedCopy)
	}
	for _, rule := range dispatcher.pageRules.checked() {
		if rule.Problem != "" {
			dispatcher.logger.Warn("a page rule has no effect", "value", rule.Value, "reason", rule.Problem)
		}
	}
	dispatcher.coreInput = input
	if err := dispatcher.useServices(); err != nil {
		return err
	}
	if !dispatcher.readOnly {
		dispatcher.openTunAtStart()
	}
	if err := dispatcher.writeConfig(); err != nil {
		return err
	}
	checkContext, cancel := context.WithTimeout(ctx, configCheckTimeout)
	defer cancel()
	return mihomo.CheckConfig(checkContext, dispatcher.options)
}

func (dispatcher *Dispatcher) collectSources(ctx context.Context) (mihomo.ConfigInput, error) {
	configured := dispatcher.settings
	input := mihomo.ConfigInput{
		ListenPort:    configured.ListenPort,
		InterfaceName: configured.InterfaceName,
		DirectDNS:     configured.DirectDNS,
		ChinaDirect:   configured.ChinaDirect && dispatcher.ensureGeoDatabase(ctx),
		Providers:     make(map[string]map[string]any),
	}
	if err := dispatcher.registry.ReplaceSource(outlet.DirectName, []outlet.Outlet{{Name: outlet.DirectName, Source: outlet.DirectName, Kind: outlet.KindDirect}}); err != nil {
		return input, err
	}
	dispatcher.nodeSources = nil
	dispatcher.sources = nil
	for _, sourceSettings := range configured.Sources {
		created, err := source.New(sourceSettings, source.Options{
			Logger: dispatcher.logger, DataDir: configured.DataDir, ReadOnly: dispatcher.readOnly, DirectIsBound: configured.InterfaceName != "",
		})
		if err != nil {
			return input, err
		}
		dispatcher.sources = append(dispatcher.sources, created)
		contribution, err := created.Prepare(ctx)
		if err != nil {
			return input, fmt.Errorf("source %q: %w", created.Name(), err)
		}
		if ctx.Err() != nil {
			return input, ctx.Err()
		}
		for _, warning := range contribution.Warnings {
			dispatcher.logger.Warn("source needs attention", "source", created.Name(), "reason", warning)
		}
		input.Proxies = append(input.Proxies, contribution.Proxies...)
		input.BypassProcesses = mergeProcesses(input.BypassProcesses, contribution.BypassProcesses)
		if contribution.Provider != nil {
			input.Providers[created.Name()] = contribution.Provider
			dispatcher.nodeSources = append(dispatcher.nodeSources, created.Name())
			continue
		}
		local := outlet.Outlet{Name: created.Name(), Source: created.Name(), Kind: outlet.KindLocalProxy}
		if err := dispatcher.registry.ReplaceSource(created.Name(), []outlet.Outlet{local}); err != nil {
			return input, err
		}
		dispatcher.logger.Info("registered local proxy", "source", created.Name(), "bypass_processes", contribution.BypassProcesses)
	}
	return input, nil
}

func (dispatcher *Dispatcher) ensureGeoDatabase(ctx context.Context) bool {
	if mihomo.HasGeoDatabase(dispatcher.settings.DataDir) {
		return true
	}
	dispatcher.logger.Info("downloading the ip database, this happens only once")
	downloadContext, cancel := context.WithTimeout(ctx, geoDatabaseTimeout)
	defer cancel()
	if err := mihomo.DownloadGeoDatabase(downloadContext, dispatcher.geoAddress, dispatcher.settings.DataDir); err != nil {
		dispatcher.logger.Warn("china_direct is disabled for this run, traffic to mainland China will use the default service", "error", err)
		return false
	}
	return true
}

func (dispatcher *Dispatcher) startCore(ctx context.Context) error {
	process, err := dispatcher.launchCore(ctx)
	if err != nil {
		return err
	}
	readyContext, cancel := context.WithTimeout(ctx, coreReadyTimeout)
	defer cancel()
	for {
		version, err := dispatcher.controller.Version(readyContext)
		if err == nil {
			if err = dispatcher.waitForEntrance(ctx); err == nil {
				err = dispatcher.waitForTun(ctx)
			}
			if err != nil {
				process.Stop(stopGrace)
				return err
			}
			dispatcher.process = process
			dispatcher.coreVersion = version
			dispatcher.tun.setUp(true)
			dispatcher.logger.Info("core started", "version", version)
			return nil
		}
		select {
		case <-process.Done():
			process.Stop(0)
			return fmt.Errorf("core exited during startup, see %s: %v", dispatcher.options.LogPath, process.ExitError())
		case <-readyContext.Done():
			process.Stop(stopGrace)
			return fmt.Errorf("core did not become ready: %w", readyContext.Err())
		case <-time.After(pollInterval):
		}
	}
}

// waitForEntrance 确认代理入口真的可以连接，因为 mihomo 打不开入口端口时不会退出。
func (dispatcher *Dispatcher) waitForEntrance(ctx context.Context) error {
	entranceContext, cancel := context.WithTimeout(ctx, entranceTimeout)
	defer cancel()
	address := localAddress(dispatcher.settings.ListenPort)
	for {
		connection, err := new(net.Dialer).DialContext(entranceContext, "tcp", address)
		if err == nil {
			return connection.Close()
		}
		if sleep(entranceContext, pollInterval) != nil {
			return fmt.Errorf("core did not open listen_port %d, see %s: %w", dispatcher.settings.ListenPort, dispatcher.options.LogPath, err)
		}
	}
}

func (dispatcher *Dispatcher) loadNodes(ctx context.Context) error {
	pending := slices.Clone(dispatcher.nodeSources)
	deadline := time.Now().Add(nodeLoadTimeout)
	for len(pending) > 0 {
		nodes, err := dispatcher.controller.ProviderNodes(ctx)
		if err != nil {
			return fmt.Errorf("list nodes: %w", err)
		}
		var remaining []string
		for _, name := range pending {
			if len(nodes[name]) == 0 {
				remaining = append(remaining, name)
				continue
			}
			if err := dispatcher.registerNodes(name, nodes[name]); err != nil {
				return err
			}
		}
		pending = remaining
		if len(pending) > 0 && time.Now().After(deadline) {
			dispatcher.logger.Warn("sources have no usable nodes", "sources", pending)
			return nil
		}
		if len(pending) > 0 {
			if err := sleep(ctx, pollInterval); err != nil {
				return err
			}
		}
	}
	return nil
}

func (dispatcher *Dispatcher) registerNodes(name string, nodes []mihomo.ProviderNode) error {
	outlets := make([]outlet.Outlet, 0, len(nodes))
	for _, node := range nodes {
		outlets = append(outlets, outlet.Outlet{Name: node.Name, Source: name, Kind: outlet.KindNode})
	}
	if slices.Equal(dispatcher.registry.Source(name), outlets) {
		return nil
	}
	if err := dispatcher.registry.ReplaceSource(name, outlets); err != nil {
		return fmt.Errorf("source %q: %w", name, err)
	}
	dispatcher.logger.Info("registered nodes", "source", name, "nodes", len(outlets))
	return nil
}

func (dispatcher *Dispatcher) startMonitor(ctx context.Context) error {
	var err error
	if dispatcher.selections, err = loadSelections(filepath.Join(dispatcher.settings.DataDir, "selections.json")); err != nil {
		return err
	}
	if dispatcher.sourceOrder, err = loadSourceOrder(filepath.Join(dispatcher.settings.DataDir, "source_order.json"), dispatcher.services.sources); err != nil {
		return err
	}
	options := monitor.Options{
		SlotPorts:        dispatcher.probePorts,
		Sites:            dispatcher.targets.Sites,
		ScreenURL:        dispatcher.screenURL,
		Timing:           dispatcher.timing,
		SourceOrder:      dispatcher.sourceOrder.order,
		ControlIsTrusted: dispatcher.isDirectReallyDirect,
		OnSelect: func(service string, selection monitor.Selection) {
			if err := dispatcher.selections.save(service, selection); err != nil {
				dispatcher.logger.Warn("the selection will not survive a restart", "service", service, "error", err)
			}
		},
		OnUpdate: dispatcher.publish,
	}
	dispatcher.monitor, err = monitor.New(dispatcher.controller, probe.NewProber(dispatcher.targets), dispatcher.registry, dispatcher.services.list(), options, dispatcher.logger)
	if err != nil {
		return err
	}
	for _, service := range dispatcher.services.list() {
		plan, err := dispatcher.services.resolve(service)
		if err != nil {
			return err
		}
		dispatcher.monitor.Prepare(service.Name, plan)
	}
	return dispatcher.monitor.Restore(ctx, dispatcher.selections.selections)
}

func (dispatcher *Dispatcher) isDirectReallyDirect() bool {
	return len(dispatcher.activeTunSources()) == 0
}

// activeTunSources 返回 TUN 开着、会截走直连流量的来源。直连指定了物理网卡时不受它们影响。
func (dispatcher *Dispatcher) activeTunSources() []string {
	if dispatcher.settings.InterfaceName != "" {
		return nil
	}
	var active []string
	for _, configured := range dispatcher.settings.Sources {
		if configured.TunAdapter != "" && platform.AdapterIsUp(configured.TunAdapter) {
			active = append(active, configured.Name)
		}
	}
	return active
}

func (dispatcher *Dispatcher) supervise(ctx context.Context) error {
	isReady := false
	var checkedEarlyAt time.Time
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-dispatcher.process.Done():
			dispatcher.logger.Error("core exited unexpectedly", "error", dispatcher.process.ExitError())
			dispatcher.tun.setUp(false)
			if err := dispatcher.recoverCore(ctx); err != nil {
				return ignoreCancellation(ctx, err)
			}
			timer.Reset(0)
		case requested := <-dispatcher.commands:
			dispatcher.runCommand(ctx, requested)
			timer.Reset(0)
		case service := <-dispatcher.suspicions:
			if time.Since(checkedEarlyAt) >= earlyCheckInterval {
				checkedEarlyAt = time.Now()
				dispatcher.logger.Info("connections are failing, checking now", "service", service)
				timer.Reset(0)
			}
		case <-timer.C:
			// 同时到达的几个操作共用一个中断信号，它可能已经被前一个用掉，所以检测之前先看有没有操作在等
			if dispatcher.waiting.Load() > 0 {
				timer.Reset(time.Millisecond)
				continue
			}
			dispatcher.resumeTun(ctx)
			timer.Reset(dispatcher.runRound(ctx))
			if !isReady && ctx.Err() == nil {
				isReady = true
				dispatcher.logger.Info("ready", "listen_port", dispatcher.settings.ListenPort)
				dispatcher.resumeSystemProxy()
			}
		}
	}
}

// runRound 刷新节点并执行一轮检测，mihomo 中途退出或用户有操作时立即返回，由 supervise 处理。
func (dispatcher *Dispatcher) runRound(ctx context.Context) time.Duration {
	roundContext, cancel := context.WithCancel(ctx)
	defer cancel()
	stopWatching := make(chan struct{})
	defer close(stopWatching)
	go func(process coreProcess) {
		select {
		case <-process.Done():
			cancel()
		case <-dispatcher.interrupts:
			cancel()
		case <-stopWatching:
		}
	}(dispatcher.process)

	err := dispatcher.refreshNodes(roundContext)
	delay := dispatcher.timing.RetryDelay
	if err == nil {
		delay, err = dispatcher.monitor.Round(roundContext)
	}
	if err != nil {
		if roundContext.Err() == nil {
			dispatcher.logger.Error("check failed, trying again", "error", err)
		}
		return dispatcher.timing.RetryDelay
	}
	return delay
}

// refreshNodes 同步来源的节点变化，包括 mihomo 自己定时更新的订阅。
func (dispatcher *Dispatcher) refreshNodes(ctx context.Context) error {
	now := time.Now()
	for _, created := range dispatcher.sources {
		refresher, canRefresh := created.(source.Refresher)
		if !canRefresh || now.Before(dispatcher.refreshAt[created.Name()]) {
			continue
		}
		dispatcher.refreshAt[created.Name()] = now.Add(nodeRefreshInterval)
		hasChanged, err := refresher.Refresh(ctx)
		if errors.Is(err, source.ErrClientNotReady) {
			continue
		}
		if err != nil {
			dispatcher.refreshAt[created.Name()] = now.Add(nodeRefreshBackoff)
			dispatcher.logger.Warn("cannot refresh nodes, keeping the current list", "source", created.Name(), "error", err)
			continue
		}
		if !hasChanged {
			continue
		}
		if err := dispatcher.controller.ReloadProvider(ctx, created.Name()); err != nil {
			return fmt.Errorf("reload nodes of source %q: %w", created.Name(), err)
		}
	}
	nodes, err := dispatcher.controller.ProviderNodes(ctx)
	if err != nil {
		return fmt.Errorf("list nodes: %w", err)
	}
	for _, name := range dispatcher.nodeSources {
		// 更新失败时 mihomo 可能暂时返回空列表，保留原有登记
		if len(nodes[name]) > 0 {
			if err := dispatcher.registerNodes(name, nodes[name]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (dispatcher *Dispatcher) recoverCore(ctx context.Context) error {
	attempts := 0
	for delay := time.Second; ; delay = min(delay*2, maxRestartDelay) {
		if err := sleep(ctx, delay); err != nil {
			return err
		}
		err := dispatcher.startCore(ctx)
		if err == nil {
			err = dispatcher.loadNodes(ctx)
		}
		if err == nil {
			err = dispatcher.monitor.Reapply(ctx)
		}
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		dispatcher.logger.Error("core restart failed", "error", err)
		dispatcher.process.Stop(stopGrace)
		if attempts++; attempts == tunRecoveryAttempts && dispatcher.tun.isOn() {
			if err := dispatcher.giveUpTun(err); err != nil {
				return err
			}
		}
	}
}

func localAddress(port int) string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
}

func mergeProcesses(existing, added []string) []string {
	for _, process := range added {
		if !slices.ContainsFunc(existing, func(known string) bool { return strings.EqualFold(known, process) }) {
			existing = append(existing, process)
		}
	}
	return existing
}

func sleep(ctx context.Context, duration time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(duration):
		return nil
	}
}

func ignoreCancellation(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return nil
	}
	return err
}
