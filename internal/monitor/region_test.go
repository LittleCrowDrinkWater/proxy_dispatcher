package monitor

import (
	"errors"
	"testing"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

// newClaudeSimulation 使用与实际相同的顺序：直连在前，其次是机场。
func newClaudeSimulation(test *testing.T, policy settings.Policy, country string) *simulation {
	test.Helper()
	simulated := newSimulation(test, policy, "direct")
	simulated.country = country
	simulated.configure(settings.ServiceSettings{Name: "global", Match: []string{"claude.ai"}, Policy: policy, Outlets: []string{"direct", "airport"}})
	return simulated
}

func (simulated *simulation) expectNoExposure() {
	simulated.test.Helper()
	if simulated.exposed != 0 {
		simulated.test.Errorf("direct access was used %d times in an unsupported region", simulated.exposed)
	}
}

func TestDirectIsUsedOnlyInSupportedRegions(test *testing.T) {
	for _, policy := range []settings.Policy{settings.PolicyPreferOrder, settings.PolicyLowestLatency, settings.PolicySticky} {
		for country, expected := range map[string]string{"SG": "direct", "CN": "airport/b", "HK": "airport/b", "": "airport/b"} {
			test.Run(string(policy)+" "+country, func(test *testing.T) {
				simulated := newClaudeSimulation(test, policy, country)
				simulated.run(time.Hour)
				simulated.expect(expected)
				simulated.expectNoExposure()
			})
		}
	}
}

func TestFailedOutletIsNotReplacedByDirectAtHome(test *testing.T) {
	simulated := newClaudeSimulation(test, settings.PolicySticky, "CN")
	simulated.run(time.Minute)
	simulated.expect("airport/b")
	for _, failure := range []condition{broken, flaky} {
		simulated.conditions["airport/b"] = failure
		simulated.run(5 * time.Minute)
		simulated.expect("airport/a")
		simulated.conditions["airport/b"], simulated.conditions["airport/a"] = working, failure
		simulated.run(5 * time.Minute)
		simulated.expect("airport/b")
		simulated.conditions["airport/a"] = working
		simulated.run(5 * time.Minute)
	}
	simulated.setSource("airport", broken)
	simulated.run(5 * time.Minute)
	simulated.expect("REJECT")
	simulated.expectNoExposure()
}

func TestRequestsRecoverThroughDirectWhenTheRegionBecomesSupported(test *testing.T) {
	simulated := newClaudeSimulation(test, settings.PolicySticky, "CN")
	simulated.setSource("airport", broken)
	simulated.run(5 * time.Minute)
	simulated.expect("REJECT")
	simulated.country = "SG"
	simulated.run(2 * time.Minute)
	simulated.expect("direct")
}

func TestDirectIsLeftAfterMovingToAnUnsupportedRegion(test *testing.T) {
	for _, isPinned := range []bool{false, true} {
		simulated := newClaudeSimulation(test, settings.PolicySticky, "SG")
		simulated.run(time.Minute)
		simulated.expect("direct")
		if isPinned {
			simulated.pin("direct")
		}
		simulated.closed = nil
		simulated.country = "CN"
		simulated.run(31 * time.Second)
		simulated.expect("airport/b")
		latest := simulated.published.Events[0]
		if latest.Reason != "direct_region_unsupported" || latest.EndedPin != isPinned {
			test.Errorf("unexpected event %+v", latest)
		}
		if len(simulated.closed) != 1 {
			test.Errorf("connections from the unsupported region must be closed, got %v", simulated.closed)
		}
	}
}

func TestOneFailedRegionQueryIsForgiven(test *testing.T) {
	simulated := newClaudeSimulation(test, settings.PolicySticky, "SG")
	simulated.run(time.Minute)
	simulated.country = ""
	for simulated.monitor.region.failures == 0 {
		simulated.run(time.Second)
	}
	simulated.country = "SG"
	simulated.run(10 * time.Minute)
	simulated.expect("direct")
	if switches := simulated.countEvents(status.EventSwitched); switches != 1 {
		test.Errorf("a single failure caused a switch, %d switches", switches)
	}
}

func TestSavedDirectIsRestoredOnlyAfterCheckingTheRegion(test *testing.T) {
	saved := map[string]Selection{"global": {Outlet: outlet.DirectName, IsPinned: true}}
	for country, expected := range map[string]string{"SG": "direct", "CN": "REJECT", "": "REJECT"} {
		simulated := newClaudeSimulation(test, settings.PolicySticky, country)
		if err := simulated.monitor.Restore(test.Context(), saved); err != nil {
			test.Fatal(err)
		}
		simulated.expect(expected)
		simulated.run(time.Minute)
		if country == "CN" {
			simulated.expect("airport/b")
		}
		simulated.expectNoExposure()
	}
}

func TestManualChangesRespectTheRegion(test *testing.T) {
	simulated := newClaudeSimulation(test, settings.PolicyPreferOrder, "SG")
	simulated.run(time.Minute)
	simulated.pin("airport/a")
	// 刚刚换了网络，程序记录的还是原来的地区
	simulated.country = "CN"
	if err := simulated.monitor.Pin(test.Context(), "global", "direct"); !errors.Is(err, status.ErrRegionUnsupported) {
		test.Errorf("unexpected result of choosing direct: %v", err)
	}
	simulated.expect("airport/a")
	simulated.monitor.region = directRegion{country: "SG", checkedAt: simulated.clock}
	if err := simulated.monitor.Release(test.Context(), "global"); err != nil {
		test.Fatal(err)
	}
	if current := simulated.current(); current == outlet.DirectName || current == "REJECT" {
		test.Errorf("releasing the pin selected %q", current)
	}
	simulated.expectNoExposure()
}

func TestRegionDoesNotMatterToOtherServices(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "direct")
	simulated.configure(settings.ServiceSettings{Name: "global", Match: []string{"company.test"}, Policy: settings.PolicySticky, Outlets: []string{"direct", "airport"}})
	simulated.country = "CN"
	simulated.run(time.Hour)
	simulated.expect("direct")
	if simulated.countryQueries != 0 {
		test.Errorf("the region was queried %d times without need", simulated.countryQueries)
	}
}

func TestRegionIsRarelyQueriedWhileAnotherOutletIsUsed(test *testing.T) {
	simulated := newClaudeSimulation(test, settings.PolicySticky, "CN")
	simulated.run(time.Minute)
	before := simulated.countryQueries
	simulated.run(time.Hour)
	if queries := simulated.countryQueries - before; queries > 7 {
		test.Errorf("%d queries within an hour", queries)
	}
}

func TestUnreachableServiceLeavesDirectWithinSeconds(test *testing.T) {
	simulated := newClaudeSimulation(test, settings.PolicySticky, "SG")
	simulated.run(time.Minute)
	simulated.expect("direct")
	simulated.country = ""
	simulated.run(10 * time.Second)
	simulated.expect("airport/b")
}
