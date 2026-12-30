package monitor

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

const (
	siteBlocked   = "youtube"
	siteOpen      = "google"
	siteOther     = "x"
	directAddress = "203.0.113.1"
)

const endless = time.Hour

type condition string

const (
	working condition = "working"
	// bypassing 模拟悄悄变成直连的客户端
	bypassing condition = "bypassing"
	broken    condition = "broken"
	// flaky 模拟时好时坏的节点：碰巧能打开，多试几次就会失败
	flaky condition = "flaky"
	// partial 模拟只有个别网站打不开的节点
	partial condition = "partial"
	// slowToAnswer 模拟检测地址都没有及时应答的直连，网络其实是通的
	slowToAnswer condition = "slow_to_answer"
)

// simulation 同时扮演 mihomo 和检测端口，时间由测试推进。
type simulation struct {
	test       *testing.T
	mutex      sync.Mutex
	clock      time.Time
	registry   *outlet.Registry
	options    Options
	monitor    *Monitor
	conditions map[string]condition
	delays     map[string]time.Duration
	loads      map[string]time.Duration
	responses  map[string]time.Duration
	// glitches 是接下来几次检测会失败，之后恢复原样
	glitches map[string]int
	// onPause 在第一次失败之后、复查之前调用
	onPause         func()
	measured        int
	downloads       int
	selected        map[string]string
	closed          []string
	saved           map[string]Selection
	isOffline       bool
	isTrusted       bool
	inspected       int
	stabilityChecks int
	flakyTurns      map[string]int
	country         string
	countryQueries  int
	// exposed 记录服务在不支持的地区使用直连的次数
	exposed   int
	published status.Snapshot
}

func newSimulation(test *testing.T, policy settings.Policy, selectors ...string) *simulation {
	test.Helper()
	simulated := &simulation{
		test:       test,
		clock:      time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC),
		registry:   outlet.NewRegistry(),
		conditions: make(map[string]condition),
		delays:     make(map[string]time.Duration),
		loads:      make(map[string]time.Duration),
		glitches:   make(map[string]int),
		selected:   make(map[string]string),
		saved:      make(map[string]Selection),
		flakyTurns: make(map[string]int),
		isTrusted:  true,
		country:    "SG",
	}
	simulated.add(outlet.DirectName, outlet.DirectName, 20)
	simulated.add("ninja", "ninja/slow", 300)
	simulated.add("ninja", "ninja/fast", 100)
	simulated.add("airport", "airport/a", 200)
	simulated.add("airport", "airport/b", 150)
	options := Options{
		SlotPorts:        []int{0, 1, 2},
		Sites:            []string{siteBlocked, siteOpen, siteOther},
		Timing:           DefaultTiming(),
		ControlIsTrusted: func() bool { return simulated.isTrusted },
		OnSelect:         func(service string, selection Selection) { simulated.saved[service] = selection },
		OnUpdate:         func(snapshot status.Snapshot) { simulated.published = snapshot },
	}
	simulated.options = options
	simulated.configure(settings.ServiceSettings{Name: "global", Match: []string{settings.DefaultMatch}, Policy: policy, Outlets: selectors})
	return simulated
}

// configure 换上新的服务配置，相当于改完配置后重新启动。
func (simulated *simulation) configure(service settings.ServiceSettings) {
	simulated.test.Helper()
	created, err := New(simulated, simulated, simulated.registry, []settings.ServiceSettings{service}, simulated.options, slog.New(slog.NewTextHandler(simulated.test.Output(), nil)))
	if err != nil {
		simulated.test.Fatal(err)
	}
	created.now = func() time.Time { return simulated.clock }
	created.wait = func(ctx context.Context, duration time.Duration) error {
		if duration > 0 && simulated.onPause != nil {
			simulated.mutex.Lock()
			defer simulated.mutex.Unlock()
			simulated.onPause()
		}
		return ctx.Err()
	}
	simulated.monitor = created
}

func (simulated *simulation) add(source, name string, delayMilliseconds int) {
	kind := outlet.KindNode
	if source == outlet.DirectName {
		kind = outlet.KindDirect
	}
	if err := simulated.registry.Add(outlet.Outlet{Name: name, Source: source, Kind: kind}); err != nil {
		simulated.test.Fatal(err)
	}
	simulated.conditions[name] = working
	simulated.delays[name] = time.Duration(delayMilliseconds) * time.Millisecond
}

func (simulated *simulation) SelectOutlet(_ context.Context, group, outletName string) error {
	simulated.mutex.Lock()
	defer simulated.mutex.Unlock()
	isKnown := slices.ContainsFunc(simulated.registry.All(), func(registered outlet.Outlet) bool { return registered.Name == outletName })
	if outletName != mihomo.RejectOutlet && !isKnown {
		return mihomo.ErrOutletNotFound
	}
	simulated.selected[group] = outletName
	if group == mihomo.ServiceGroupName("global") && outletName == outlet.DirectName && !probe.IsSupportedCountry(simulated.country) {
		simulated.exposed++
	}
	return nil
}

func (simulated *simulation) MeasureDelay(_ context.Context, target outlet.Outlet, _ string, _ time.Duration) (time.Duration, error) {
	simulated.mutex.Lock()
	defer simulated.mutex.Unlock()
	simulated.measured++
	if simulated.isOffline || simulated.conditions[target.Name] == broken {
		return 0, nil
	}
	return simulated.delays[target.Name], nil
}

func (simulated *simulation) CloseConnections(_ context.Context, _, keptOutlet string) error {
	simulated.closed = append(simulated.closed, keptOutlet)
	return nil
}

func (simulated *simulation) Inspect(_ context.Context, port int, quickSite string) probe.Observation {
	simulated.mutex.Lock()
	defer simulated.mutex.Unlock()
	simulated.inspected++
	name := simulated.selected[mihomo.ProbeSlotName(port)]
	current := simulated.conditions[name]
	if simulated.isOffline || current == broken || current == slowToAnswer {
		return probe.Observation{Complete: true}
	}
	if simulated.glitches[name] > 0 {
		simulated.glitches[name]--
		return probe.Observation{Complete: true}
	}
	// 严格地一次失败、一次成功，连续两次快速检测永远不会都失败
	if current == flaky {
		simulated.flakyTurns[name]++
		if simulated.flakyTurns[name]%2 == 1 {
			quickSite = ""
		}
	}
	opened, exit := []string{siteBlocked, siteOpen, siteOther}, "exit of "+name
	if current == partial {
		opened = []string{siteBlocked, siteOpen}
	}
	if name == outlet.DirectName || current == bypassing {
		opened, exit = []string{siteOpen}, directAddress
	}
	if quickSite != "" && slices.Contains(opened, quickSite) {
		return probe.Observation{Opened: []string{quickSite}, Duration: simulated.responses[name]}
	}
	return probe.Observation{Opened: opened, ExitAddress: exit, Complete: true}
}

func (simulated *simulation) IsStable(_ context.Context, port int, _ []string) bool {
	simulated.mutex.Lock()
	defer simulated.mutex.Unlock()
	simulated.stabilityChecks++
	return simulated.conditions[simulated.selected[mihomo.ProbeSlotName(port)]] != flaky
}

// MeasureLoad 在用时设为 endless 时一直不返回，直到被取消。
func (simulated *simulation) MeasureLoad(ctx context.Context, port int) time.Duration {
	simulated.mutex.Lock()
	simulated.downloads++
	load := simulated.loads[simulated.selected[mihomo.ProbeSlotName(port)]]
	simulated.mutex.Unlock()
	if load == endless {
		<-ctx.Done()
		return 0
	}
	return load
}

func (simulated *simulation) IsConnected(_ context.Context, _ int) bool {
	simulated.mutex.Lock()
	defer simulated.mutex.Unlock()
	return !simulated.isOffline && simulated.conditions[outlet.DirectName] == slowToAnswer
}

func (simulated *simulation) QueryCountry(_ context.Context, port int) string {
	simulated.mutex.Lock()
	defer simulated.mutex.Unlock()
	simulated.countryQueries++
	if selected := simulated.selected[mihomo.ProbeSlotName(port)]; selected != outlet.DirectName {
		simulated.test.Errorf("the region was queried through %q", selected)
	}
	if simulated.isOffline {
		return ""
	}
	return simulated.country
}

func (simulated *simulation) setSource(source string, updated condition) {
	for name := range simulated.conditions {
		if strings.HasPrefix(name, source+"/") {
			simulated.conditions[name] = updated
		}
	}
}

func (simulated *simulation) current() string {
	return simulated.selected[mihomo.ServiceGroupName("global")]
}

// run 推进指定的时间，期间按监控自己要求的间隔执行检测。
func (simulated *simulation) run(duration time.Duration) {
	simulated.test.Helper()
	for deadline := simulated.clock.Add(duration); simulated.clock.Before(deadline); {
		delay, err := simulated.monitor.Round(simulated.test.Context())
		if err != nil {
			simulated.test.Fatal(err)
		}
		simulated.clock = simulated.clock.Add(delay)
	}
}

func (simulated *simulation) expect(expected string) {
	simulated.test.Helper()
	if actual := simulated.current(); actual != expected {
		simulated.test.Fatalf("expected %q to be selected, got %q", expected, actual)
	}
}
