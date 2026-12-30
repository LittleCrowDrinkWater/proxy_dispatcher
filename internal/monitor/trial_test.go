package monitor

import (
	"slices"
	"testing"
	"time"

	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func TestSlowReplacementIsAvoided(test *testing.T) {
	cases := map[string]struct {
		loads    map[string]time.Duration
		expected string
	}{
		"lowest delay is good enough": {map[string]time.Duration{"ninja/fast": 100 * time.Millisecond, "ninja/second": 200 * time.Millisecond, "ninja/third": 180 * time.Millisecond}, "ninja/second"},
		"lowest delay is very slow":   {map[string]time.Duration{"ninja/fast": 100 * time.Millisecond, "ninja/second": 2 * time.Second, "ninja/third": 200 * time.Millisecond}, "ninja/third"},
		// 来源的先后由用户决定，不能因为慢就换到别的来源
		"the whole source is slow": {map[string]time.Duration{"ninja/fast": time.Second, "ninja/second": 3 * time.Second, "ninja/third": 2 * time.Second, "ninja/slow": 2500 * time.Millisecond}, "ninja/third"},
		"speed is unknown":         {nil, "ninja/second"},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
			simulated.add("ninja", "ninja/second", 130)
			simulated.add("ninja", "ninja/third", 170)
			simulated.loads = testCase.loads
			simulated.run(10 * time.Minute)
			simulated.expect("ninja/fast")
			simulated.conditions["ninja/fast"] = broken
			simulated.round()
			simulated.expect(testCase.expected)
			simulated.conditions["ninja/fast"] = working
			simulated.run(time.Hour)
			simulated.expect(testCase.expected)
		})
	}
}

// 每次下载都要消耗代理流量，不换出口时不能下载。
func TestNothingIsDownloadedWhileTheOutletWorks(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	// 首选来源只有两个节点，别的来源不用比
	if simulated.downloads != 2 {
		test.Errorf("unexpected number of downloads for the first choice: %d", simulated.downloads)
	}
	before := simulated.downloads
	simulated.run(24 * time.Hour)
	if simulated.downloads != before {
		test.Errorf("%d downloads without any switch", simulated.downloads-before)
	}
}

func TestSlowNodeIsUsedWhenEveryNodeIsSlow(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja")
	for _, name := range []string{"ninja/1", "ninja/2", "ninja/3", "ninja/4", "ninja/5", "ninja/6", "ninja/7", "ninja/8", "ninja/9"} {
		simulated.add("ninja", name, 120)
		simulated.loads[name] = 2 * time.Second
	}
	simulated.loads["ninja/fast"] = 2 * time.Second
	simulated.round()
	if simulated.current() == "" || simulated.downloads > trialLimit*trialSize {
		test.Errorf("selected %q after %d downloads", simulated.current(), simulated.downloads)
	}
}

func TestTrialsSkipOutletsKnownToFail(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "direct", "ninja", "airport")
	for _, name := range []string{"ninja/dead", "ninja/failed", "ninja/unreliable"} {
		simulated.add("ninja", name, 120)
	}
	simulated.conditions["ninja/dead"] = broken
	simulated.run(time.Minute)
	tracker := simulated.monitor.tracker
	tracker.RecordVerdict("ninja/failed", probe.VerdictUnreachable, simulated.clock)
	for _, ago := range []time.Duration{5 * time.Minute, 2 * time.Minute} {
		tracker.RecordVerdict("ninja/unreliable", probe.VerdictUnreachable, simulated.clock.Add(-ago))
	}
	tracker.RecordVerdict("ninja/unreliable", probe.VerdictHealthy, simulated.clock)
	var names []string
	for _, candidate := range simulated.monitor.trials(simulated.monitor.services[0], "", trialSize) {
		names = append(names, candidate.Name)
	}
	if !slices.Equal(names, []string{"ninja/slow"}) || simulated.current() != "ninja/fast" {
		test.Errorf("unexpected outlets to try: %v, current %q", names, simulated.current())
	}
}

func TestComparisonDoesNotWaitForTheSlowest(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja")
	simulated.loads = map[string]time.Duration{"ninja/fast": endless, "ninja/slow": 100 * time.Millisecond}
	started := time.Now()
	simulated.round()
	simulated.expect("ninja/slow")
	if spent := time.Since(started); spent < loadGrace || spent > 4*loadGrace {
		test.Errorf("the comparison took %v", spent)
	}
	if load := simulated.monitor.tracker.Status("ninja/fast").Load; load < loadGrace {
		test.Errorf("the unfinished download was recorded as %v", load)
	}
}

func TestSluggishOutletIsReplacedWithinItsSource(test *testing.T) {
	cases := map[string]struct {
		policy   settings.Policy
		pinned   bool
		response time.Duration
		load     time.Duration
		expected string
	}{
		"slow for minutes":             {settings.PolicyPreferOrder, false, 1500 * time.Millisecond, 200 * time.Millisecond, "ninja/slow"},
		"not that slow":                {settings.PolicyPreferOrder, false, 900 * time.Millisecond, 200 * time.Millisecond, "ninja/fast"},
		"the alternative is slow too":  {settings.PolicyPreferOrder, false, 1500 * time.Millisecond, 2 * time.Second, "ninja/fast"},
		"accounts stay where they are": {settings.PolicySticky, false, 1500 * time.Millisecond, 200 * time.Millisecond, "ninja/fast"},
		"chosen by the user":           {settings.PolicyPreferOrder, true, 1500 * time.Millisecond, 200 * time.Millisecond, "ninja/fast"},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			simulated := newSimulation(test, testCase.policy, "ninja", "airport")
			simulated.loads = map[string]time.Duration{"ninja/fast": 100 * time.Millisecond, "ninja/slow": testCase.load}
			simulated.responses = map[string]time.Duration{"ninja/fast": 200 * time.Millisecond}
			simulated.run(20 * time.Minute)
			if testCase.pinned {
				if err := simulated.monitor.Pin(test.Context(), "global", "ninja/fast"); err != nil {
					test.Fatal(err)
				}
			}
			closed := len(simulated.closed)
			simulated.responses["ninja/fast"] = testCase.response
			simulated.run(2 * time.Minute)
			simulated.expect("ninja/fast")
			simulated.run(20 * time.Minute)
			simulated.expect(testCase.expected)
			if len(simulated.closed) != closed {
				test.Error("connections that still work were closed")
			}
			if simulated.downloads > 6 {
				test.Errorf("%d downloads", simulated.downloads)
			}
		})
	}
}

func TestSlowNetworkDoesNotCauseSwitchingBackAndForth(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.loads = map[string]time.Duration{"ninja/fast": 100 * time.Millisecond, "ninja/slow": 100 * time.Millisecond}
	simulated.run(10 * time.Minute)
	simulated.responses = map[string]time.Duration{"ninja/fast": 1500 * time.Millisecond, "ninja/slow": 1500 * time.Millisecond}
	switches := simulated.countEvents(status.EventSwitched)
	simulated.run(time.Hour)
	if more := simulated.countEvents(status.EventSwitched) - switches; more != 0 {
		test.Errorf("%d switches although every node is slow", more)
	}
}
