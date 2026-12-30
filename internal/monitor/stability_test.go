package monitor

import (
	"slices"
	"testing"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func (simulated *simulation) countEvents(kind status.EventKind) int {
	count := 0
	for _, event := range simulated.published.Events {
		if event.Kind == kind {
			count++
		}
	}
	return count
}

func TestUnstableOutletIsReplacedWithoutClosingConnections(test *testing.T) {
	for _, policy := range []settings.Policy{settings.PolicyPreferOrder, settings.PolicySticky} {
		test.Run(string(policy), func(test *testing.T) {
			simulated := newSimulation(test, policy, "ninja", "airport")
			simulated.run(time.Minute)
			simulated.expect("ninja/fast")
			simulated.conditions["ninja/fast"] = flaky
			simulated.run(3 * time.Minute)
			simulated.expect("ninja/slow")
			if latest := simulated.published.Events[0]; latest.Reason != "current_outlet_unstable" {
				test.Errorf("unexpected event %+v", latest)
			}
			if len(simulated.closed) != 0 {
				test.Errorf("connections that still work were closed: %v", simulated.closed)
			}
			simulated.run(30 * time.Minute)
			simulated.expect("ninja/slow")
		})
	}
}

func TestUnstableOutletIsNotChosenAsReplacement(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.conditions["ninja/slow"] = flaky
	simulated.conditions["ninja/fast"] = broken
	simulated.run(time.Minute)
	simulated.expect("airport/b")
	if switches := simulated.countEvents(status.EventSwitched); switches != 2 {
		test.Errorf("expected the first choice and one replacement, got %d switches", switches)
	}
}

func TestSelectionIsKeptWhenEverythingIsUnstable(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.setSource("ninja", flaky)
	simulated.setSource("airport", flaky)
	simulated.run(5 * time.Minute)
	before := simulated.stabilityChecks
	simulated.run(time.Hour)
	simulated.expect("ninja/fast")
	if switches := simulated.countEvents(status.EventSwitched); switches != 1 {
		test.Errorf("the service moved between unstable outlets, %d switches", switches)
	}
	if perMinute := float64(simulated.stabilityChecks-before) / 60; perMinute > 8 {
		test.Errorf("too many stability checks: %.1f per minute", perMinute)
	}
}

func TestBriefInstabilityDoesNotCauseASwitch(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.conditions["ninja/fast"] = flaky
	simulated.onPause = func() { simulated.conditions["ninja/fast"] = working }
	simulated.run(10 * time.Minute)
	simulated.expect("ninja/fast")
	if simulated.conditions["ninja/fast"] == flaky {
		test.Error("the outlet was not checked again")
	}
}

func TestDirectIsKeptWhenOnlyTheTestSitesAreSlow(test *testing.T) {
	for _, current := range []condition{slowToAnswer, broken} {
		test.Run(string(current), func(test *testing.T) {
			simulated := newSimulation(test, settings.PolicySticky, "direct")
			// 其他服务的出口正常，说明不是断网
			simulated.monitor.services = append(simulated.monitor.services, &serviceState{name: "other", policy: settings.PolicySticky, selectors: mustSelect(test, "airport")})
			simulated.run(time.Minute)
			simulated.conditions[outlet.DirectName] = current
			simulated.run(10 * time.Minute)
			simulated.expect(outlet.DirectName)
			if simulated.countEvents(status.EventRejected) != 0 {
				test.Error("a service that allows direct access must not be rejected")
			}
			verdict := simulated.monitor.tracker.Status(outlet.DirectName).Verdict
			if expected := map[condition]string{slowToAnswer: "healthy", broken: "unreachable"}[current]; string(verdict) != expected {
				test.Errorf("expected direct to be %s, got %s", expected, verdict)
			}
		})
	}
}

func mustSelect(test *testing.T, selectors ...string) []outlet.Selector {
	test.Helper()
	service := settings.ServiceSettings{Name: "other", Policy: settings.PolicySticky, Outlets: slices.Clone(selectors)}
	parsed, err := service.Selectors()
	if err != nil {
		test.Fatal(err)
	}
	return parsed
}

func TestOutletThatMissesASiteIsReplacedForTheDefaultService(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.conditions["ninja/fast"] = partial
	simulated.run(4 * time.Minute)
	simulated.expect("ninja/slow")
	if latest := simulated.published.Events[0]; latest.Reason != "current_outlet_misses_sites" {
		test.Errorf("unexpected event %+v", latest)
	}
	index := slices.IndexFunc(simulated.published.Outlets, func(described status.Outlet) bool { return described.Name == "ninja/fast" })
	if verdict := simulated.published.Outlets[index].Verdict; verdict != "degraded" {
		test.Errorf("the page must show the problem, got %q", verdict)
	}
	simulated.run(time.Hour)
	simulated.expect("ninja/slow")
	if len(simulated.closed) != 0 {
		test.Errorf("connections that still work were closed: %v", simulated.closed)
	}
}

func TestMissingSiteDoesNotMatterToOtherServices(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.configure(settings.ServiceSettings{Name: "global", Match: []string{"claude.test"}, Policy: settings.PolicySticky, Outlets: []string{"ninja", "airport"}})
	simulated.run(time.Minute)
	simulated.conditions["ninja/fast"] = partial
	simulated.run(5 * time.Minute)
	before := simulated.inspected + simulated.stabilityChecks
	simulated.run(time.Hour)
	simulated.expect("ninja/fast")
	if perMinute := float64(simulated.inspected+simulated.stabilityChecks-before) / 60; perMinute > 4 {
		test.Errorf("a known missing site causes too many checks: %.1f per minute", perMinute)
	}
}

func TestPinnedOutletMayMissASite(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	if err := simulated.monitor.Pin(test.Context(), "global", "airport/a"); err != nil {
		test.Fatal(err)
	}
	simulated.conditions["airport/a"] = partial
	simulated.run(30 * time.Minute)
	simulated.expect("airport/a")
	simulated.conditions["airport/a"] = flaky
	simulated.run(5 * time.Minute)
	simulated.expect("ninja/fast")
}

func TestSiteThatNobodyCanOpenIsNotHeldAgainstAnOutlet(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.setSource("ninja", partial)
	simulated.setSource("airport", partial)
	simulated.run(2 * time.Hour)
	simulated.expect("ninja/fast")
	if switches := simulated.countEvents(status.EventSwitched); switches != 1 {
		test.Errorf("the service moved although no outlet is better, %d switches", switches)
	}
}

func TestSiteThatOpensAgainIsForgiven(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.conditions["ninja/fast"] = partial
	simulated.setSource("airport", partial)
	simulated.conditions["ninja/slow"] = broken
	simulated.run(10 * time.Minute)
	simulated.expect("ninja/fast")
	simulated.conditions["ninja/fast"] = working
	simulated.run(25 * time.Minute)
	if simulated.monitor.tracker.Status("ninja/fast").IsPartial {
		test.Error("the outlet opens every site again but is still marked")
	}
}
