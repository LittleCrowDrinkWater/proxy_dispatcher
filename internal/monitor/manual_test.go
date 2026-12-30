package monitor

import (
	"errors"
	"slices"
	"testing"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func (simulated *simulation) pin(outletName string) {
	simulated.test.Helper()
	if err := simulated.monitor.Pin(simulated.test.Context(), "global", outletName); err != nil {
		simulated.test.Fatal(err)
	}
}

func TestPinnedOutletIsKeptWhileItWorks(test *testing.T) {
	for _, policy := range []settings.Policy{settings.PolicyPreferOrder, settings.PolicyLowestLatency, settings.PolicySticky} {
		test.Run(string(policy), func(test *testing.T) {
			simulated := newSimulation(test, policy, "ninja", "airport")
			simulated.run(10 * time.Minute)
			simulated.pin("airport/a")
			simulated.expect("airport/a")
			if !slices.Equal(simulated.closed, []string{"airport/a"}) {
				test.Errorf("old connections must be closed so that the choice takes effect, got %v", simulated.closed)
			}
			simulated.run(time.Hour)
			simulated.expect("airport/a")
			if service := simulated.published.Services[0]; !service.IsPinned || service.Current != "airport/a" {
				test.Errorf("the page does not show the pinned outlet: %+v", service)
			}
		})
	}
}

func TestFailedPinReturnsToAutomatic(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.pin("airport/a")
	simulated.run(time.Minute)
	simulated.conditions["airport/a"] = broken
	simulated.run(time.Minute)
	simulated.expect("ninja/fast")
	if simulated.saved["global"] != (Selection{Outlet: "ninja/fast"}) {
		test.Errorf("the pin must not survive: %+v", simulated.saved)
	}
	if latest := simulated.published.Events[0]; latest.Kind != status.EventSwitched || !latest.EndedPin {
		test.Errorf("the page does not explain why the pin ended: %+v", latest)
	}
}

func TestPinEndsWhenNothingWorks(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "airport")
	simulated.run(time.Minute)
	simulated.pin("airport/a")
	simulated.setSource("airport", broken)
	simulated.run(time.Minute)
	if simulated.saved["global"] != (Selection{Outlet: "airport/a"}) || simulated.published.Services[0].IsPinned {
		test.Errorf("unexpected selection after rejecting: %+v", simulated.saved)
	}
}

func TestPinGivesAPreviouslyFailedOutletAnotherChance(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.setSource("ninja", bypassing)
	simulated.run(time.Minute)
	simulated.expect("airport/b")
	simulated.setSource("ninja", working)
	simulated.pin("ninja/fast")
	simulated.run(10 * time.Minute)
	simulated.expect("ninja/fast")
}

func TestReleaseReturnsToTheBestOutletAtOnce(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.pin("airport/a")
	simulated.run(5 * time.Minute)
	if err := simulated.monitor.Release(test.Context(), "global"); err != nil {
		test.Fatal(err)
	}
	simulated.expect("ninja/fast")
	if latest := simulated.published.Events[0]; latest.Kind != status.EventReleased || latest.From != "airport/a" || latest.To != "ninja/fast" {
		test.Errorf("unexpected event: %+v", latest)
	}
	if simulated.saved["global"].IsPinned {
		test.Error("the pin was not removed")
	}
	recorded := len(simulated.published.Events)
	if err := simulated.monitor.Release(test.Context(), "global"); err != nil || len(simulated.published.Events) != recorded {
		test.Errorf("releasing twice must change nothing, error %v", err)
	}
}

func TestPinSurvivesARestart(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	if err := simulated.monitor.Restore(test.Context(), map[string]Selection{"global": {Outlet: "airport/a", IsPinned: true}}); err != nil {
		test.Fatal(err)
	}
	simulated.run(time.Hour)
	simulated.expect("airport/a")
}

func TestOnlyCandidatesCanBePinned(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja")
	simulated.run(time.Minute)
	for _, outletName := range []string{"direct", "airport/a", "missing", ""} {
		if err := simulated.monitor.Pin(test.Context(), "global", outletName); !errors.Is(err, status.ErrOutletNotAllowed) {
			test.Errorf("pinning %q: unexpected error %v", outletName, err)
		}
	}
	if err := simulated.monitor.Pin(test.Context(), "missing", "ninja/fast"); !errors.Is(err, status.ErrUnknownService) {
		test.Errorf("unexpected error %v", err)
	}
	simulated.expect("ninja/fast")
}

func newSimulationWithManualNode(test *testing.T, policy settings.Policy) *simulation {
	test.Helper()
	simulated := newSimulation(test, policy)
	simulated.configure(settings.ServiceSettings{Name: "global", Policy: policy, Outlets: []string{"ninja", "airport"}, ManualOnly: []string{"ninja:fast"}})
	return simulated
}

func TestManualOnlyOutletIsNeverChosenAutomatically(test *testing.T) {
	for _, policy := range []settings.Policy{settings.PolicyPreferOrder, settings.PolicyLowestLatency, settings.PolicySticky} {
		test.Run(string(policy), func(test *testing.T) {
			simulated := newSimulationWithManualNode(test, policy)
			simulated.run(20 * time.Minute)
			if simulated.current() == "ninja/fast" || simulated.current() == mihomo.RejectOutlet {
				test.Fatalf("unexpected outlet %q", simulated.current())
			}
			for _, name := range []string{"ninja/slow", "airport/a", "airport/b"} {
				simulated.conditions[name] = broken
			}
			simulated.run(20 * time.Minute)
			simulated.expect(mihomo.RejectOutlet)
			published := simulated.published.Services[0]
			if !slices.Equal(published.ManualOnly, []string{"ninja/fast"}) || slices.Contains(published.Standbys, "ninja/fast") {
				test.Errorf("unexpected description: %+v", published)
			}
		})
	}
}

func TestManualOnlyOutletIsUsedOnlyWhilePinned(test *testing.T) {
	simulated := newSimulationWithManualNode(test, settings.PolicySticky)
	simulated.run(time.Minute)
	simulated.pin("ninja/fast")
	simulated.run(time.Hour)
	simulated.expect("ninja/fast")

	simulated.setSource("airport", broken)
	simulated.conditions["ninja/slow"] = broken
	simulated.run(10 * time.Minute)
	if err := simulated.monitor.Release(test.Context(), "global"); err != nil {
		test.Fatal(err)
	}
	simulated.conditions["ninja/slow"] = working
	simulated.run(5 * time.Minute)
	simulated.expect("ninja/slow")
}

func TestSavedChoiceIsDroppedOnceItBecomesManualOnly(test *testing.T) {
	for isPinned, expected := range map[bool]string{false: "ninja/slow", true: "ninja/fast"} {
		simulated := newSimulationWithManualNode(test, settings.PolicySticky)
		if err := simulated.monitor.Restore(test.Context(), map[string]Selection{"global": {Outlet: "ninja/fast", IsPinned: isPinned}}); err != nil {
			test.Fatal(err)
		}
		simulated.run(time.Minute)
		simulated.expect(expected)
	}
}
