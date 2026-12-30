package monitor

import (
	"slices"
	"testing"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func TestFirstRoundPicksTheFastestNodeOfThePreferredSource(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Second)
	simulated.expect("ninja/fast")
	if simulated.saved["global"] != (Selection{Outlet: "ninja/fast"}) {
		test.Errorf("the selection was not reported: %v", simulated.saved)
	}
}

func TestFailedSourceIsReplacedAndRestoredAfterObservation(test *testing.T) {
	for _, failure := range []condition{broken, bypassing} {
		test.Run(string(failure), func(test *testing.T) {
			simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
			simulated.run(3 * time.Minute)
			simulated.setSource("ninja", failure)
			simulated.run(45 * time.Second)
			simulated.expect("airport/b")
			if !slices.Equal(simulated.closed, []string{"airport/b"}) {
				test.Errorf("connections of the failed outlet must be closed once, got %v", simulated.closed)
			}
			simulated.setSource("ninja", working)
			simulated.run(4 * time.Minute)
			simulated.expect("airport/b")
			// 没有响应的节点要等到下一次批量测延迟才会重新进入候选
			simulated.run(16 * time.Minute)
			simulated.expect("ninja/fast")
			if len(simulated.closed) != 1 {
				test.Errorf("returning to a recovered outlet must not interrupt connections: %v", simulated.closed)
			}
		})
	}
}

func TestPublishedStatusExplainsTheSwitch(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.setSource("ninja", bypassing)
	simulated.run(time.Minute)
	published := simulated.published
	latest := published.Events[0]
	if latest.Kind != status.EventSwitched || latest.From != "ninja/fast" || latest.To != "airport/b" || latest.Reason != "current_outlet_failed" {
		test.Errorf("unexpected latest event: %+v", latest)
	}
	if service := published.Services[0]; service.Current != "airport/b" || len(service.Candidates) != 4 {
		test.Errorf("unexpected service: %+v", service)
	}
	index := slices.IndexFunc(published.Outlets, func(described status.Outlet) bool { return described.Name == "ninja/fast" })
	if failed := published.Outlets[index]; failed.Label != "fast" || failed.Verdict != "not_proxied" {
		test.Errorf("unexpected outlet: %+v", failed)
	}
	if control := published.Control; !control.IsUsable || !slices.Equal(control.BlockedSites, []string{siteBlocked, siteOther}) {
		test.Errorf("unexpected control: %+v", control)
	}
}

func TestOneFailureDoesNotCauseASwitch(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.conditions["ninja/fast"] = broken
	simulated.onPause = func() { simulated.conditions["ninja/fast"] = working }
	simulated.run(5 * time.Minute)
	simulated.expect("ninja/fast")
	if simulated.conditions["ninja/fast"] == broken {
		test.Error("the outlet was not checked again")
	}
	if len(simulated.closed) != 0 {
		test.Errorf("connections were closed after a single failure: %v", simulated.closed)
	}
}

func TestStickyServiceStaysOnTheReplacement(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.setSource("ninja", broken)
	simulated.run(time.Minute)
	simulated.setSource("ninja", working)
	simulated.run(time.Hour)
	simulated.expect("airport/b")
}

func TestRestoredSelectionIsKeptWhileItWorks(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	if err := simulated.monitor.Restore(test.Context(), map[string]Selection{"global": {Outlet: "airport/a"}}); err != nil {
		test.Fatal(err)
	}
	simulated.expect("airport/a")
	simulated.run(time.Hour)
	simulated.expect("airport/a")
}

func TestRequestsAreRejectedWhenNothingWorks(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.setSource("ninja", bypassing)
	simulated.setSource("airport", broken)
	simulated.run(time.Minute)
	simulated.expect(mihomo.RejectOutlet)
	before := simulated.inspected
	simulated.run(10 * time.Minute)
	simulated.expect(mihomo.RejectOutlet)
	if perMinute := (simulated.inspected - before) / 10; perMinute > 15 {
		test.Errorf("too many checks while nothing works: %d per minute", perMinute)
	}
	simulated.conditions["airport/a"] = working
	simulated.run(2 * time.Minute)
	simulated.expect("airport/a")
}

func TestOfflineNetworkKeepsTheSelection(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.isOffline = true
	simulated.run(30 * time.Minute)
	simulated.expect("ninja/fast")
	simulated.isOffline = false
	simulated.run(time.Minute)
	simulated.expect("ninja/fast")
	if len(simulated.closed) != 0 {
		test.Errorf("connections were closed while offline: %v", simulated.closed)
	}
}

func TestLowestLatencyOnlySwitchesForAClearGain(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyLowestLatency, "airport", "ninja")
	simulated.run(time.Minute)
	simulated.expect("ninja/fast")
	simulated.delays["airport/b"] = 80 * time.Millisecond
	simulated.run(30 * time.Minute)
	simulated.expect("ninja/fast")
	simulated.delays["ninja/fast"] = 400 * time.Millisecond
	simulated.run(20 * time.Minute)
	simulated.expect("airport/b")
}

func TestDisappearedOutletIsReplaced(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	if err := simulated.registry.ReplaceSource("ninja", []outlet.Outlet{{Name: "ninja/slow", Source: "ninja", Kind: outlet.KindNode}}); err != nil {
		test.Fatal(err)
	}
	simulated.run(time.Second)
	simulated.expect("ninja/slow")
}

func TestDirectServiceSurvivesProxyFailures(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "direct", "airport")
	simulated.run(time.Minute)
	simulated.setSource("airport", broken)
	simulated.run(10 * time.Minute)
	simulated.expect(outlet.DirectName)
	simulated.setSource("airport", working)
	simulated.conditions[outlet.DirectName] = broken
	simulated.run(3 * time.Minute)
	if current := simulated.current(); current != "airport/a" && current != "airport/b" {
		test.Fatalf("expected a proxy node after direct access failed, got %q", current)
	}
}

func TestUntrustedControlStillDetectsBypassing(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.isTrusted = false
	simulated.run(3 * time.Minute)
	simulated.expect("ninja/fast")
	simulated.setSource("ninja", bypassing)
	simulated.run(time.Minute)
	simulated.expect("airport/b")
}

func TestCheckEverythingDoesNotWaitForTheSchedule(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	delayOf := func(name string) int64 {
		index := slices.IndexFunc(simulated.published.Outlets, func(shown status.Outlet) bool { return shown.Name == name })
		return simulated.published.Outlets[index].DelayMilliseconds
	}
	before := delayOf("airport/b")
	simulated.delays["airport/b"] = 40 * time.Millisecond
	simulated.run(time.Second)
	if delayOf("airport/b") != before {
		test.Fatal("delays are measured too often for this test to be meaningful")
	}
	simulated.monitor.CheckEverything()
	simulated.run(time.Second)
	if delay := delayOf("airport/b"); delay != 40 {
		test.Errorf("the outlets were not measured again, got %d", delay)
	}
}

// 刚搜索过又没有结果时不会马上重试，这时断网也不能当成出口失效。
func TestOfflineIsRecognizedRightAfterAFutileSearch(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.monitor.services[0].futileSearchAt = simulated.clock
	simulated.isOffline = true
	simulated.run(10 * time.Minute)
	simulated.expect("ninja/fast")
}
