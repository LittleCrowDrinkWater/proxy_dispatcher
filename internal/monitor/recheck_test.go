package monitor

import (
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func (simulated *simulation) round() {
	simulated.test.Helper()
	if _, err := simulated.monitor.Round(simulated.test.Context()); err != nil {
		simulated.test.Fatal(err)
	}
}

func TestFailedOutletIsReplacedInTheSameRound(test *testing.T) {
	for name, prepare := range map[string]func(*simulation) string{
		"one node": func(simulated *simulation) string {
			simulated.conditions["ninja/fast"] = broken
			return "ninja/slow"
		},
		"a whole source": func(simulated *simulation) string {
			simulated.setSource("ninja", broken)
			return "airport/b"
		},
	} {
		test.Run(name, func(test *testing.T) {
			simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
			simulated.run(10 * time.Minute)
			simulated.expect("ninja/fast")
			expected := prepare(simulated)
			simulated.round()
			simulated.expect(expected)
			if latest := simulated.published.Events[0]; latest.Reason != "current_outlet_failed" {
				test.Errorf("unexpected event %+v", latest)
			}
		})
	}
}

// 每次复查都碰巧成功，连续失败的次数永远到不了两次。
func TestOutletThatKeepsFailingBrieflyIsReplaced(test *testing.T) {
	for _, isPinned := range []bool{false, true} {
		simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
		simulated.run(5 * time.Minute)
		if isPinned {
			if err := simulated.monitor.Pin(test.Context(), "global", "ninja/fast"); err != nil {
				test.Fatal(err)
			}
		}
		simulated.glitches["ninja/fast"] = 1
		simulated.run(2 * time.Minute)
		simulated.expect("ninja/fast")
		simulated.glitches["ninja/fast"] = 1
		simulated.run(time.Minute)
		simulated.expect("ninja/slow")
		if latest := simulated.published.Events[0]; latest.Reason != "current_outlet_unstable" || latest.EndedPin != isPinned {
			test.Errorf("unexpected event %+v", latest)
		}
		if len(simulated.closed) != 0 && !isPinned {
			test.Errorf("connections that still work were closed: %v", simulated.closed)
		}
	}
}

func TestServiceDoesNotReturnToAnUnreliableOutlet(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(5 * time.Minute)
	for range 2 {
		simulated.glitches["ninja/fast"] = 1
		simulated.run(2 * time.Minute)
	}
	simulated.expect("ninja/slow")
	simulated.conditions["ninja/slow"] = broken
	simulated.run(time.Minute)
	simulated.expect("airport/b")
	if switches := simulated.countEvents(status.EventSwitched); switches != 3 {
		test.Errorf("the service went back to an outlet that keeps failing, %d switches", switches)
	}
}

func TestFailuresFarApartAreTolerated(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	for range 10 {
		simulated.glitches["ninja/fast"] = 1
		simulated.run(20 * time.Minute)
		simulated.expect("ninja/fast")
	}
	if switches := simulated.countEvents(status.EventSwitched); switches != 1 {
		test.Errorf("expected only the first choice, got %d switches", switches)
	}
}

// 没有更好的选择时，反复出故障的出口也比拒绝请求好。
func TestUnreliableOutletIsKeptWithoutAnAlternative(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja")
	simulated.conditions["ninja/slow"] = broken
	simulated.run(time.Minute)
	for range 3 {
		simulated.glitches["ninja/fast"] = 1
		simulated.run(2 * time.Minute)
	}
	simulated.expect("ninja/fast")
	if simulated.countEvents(status.EventRejected) != 0 {
		test.Error("requests were rejected although the outlet works")
	}
}

func TestGoingOfflineDuringTheRecheckIsNotHeldAgainstTheOutlet(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(5 * time.Minute)
	for range 3 {
		simulated.isOffline = true
		simulated.run(2 * time.Minute)
		simulated.isOffline = false
		simulated.run(2 * time.Minute)
	}
	simulated.expect("ninja/fast")
	if incidents := simulated.monitor.tracker.Status("ninja/fast").Incidents(simulated.clock); incidents != 0 {
		test.Errorf("being offline was recorded as %d incidents", incidents)
	}
	if switches := simulated.countEvents(status.EventSwitched); switches != 1 {
		test.Errorf("the service moved because of the network, %d switches", switches)
	}
}

func TestPinnedOutletStartsWithACleanRecord(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(5 * time.Minute)
	for range 2 {
		simulated.glitches["ninja/fast"] = 1
		simulated.run(2 * time.Minute)
	}
	simulated.expect("ninja/slow")
	if err := simulated.monitor.Pin(test.Context(), "global", "ninja/fast"); err != nil {
		test.Fatal(err)
	}
	simulated.run(5 * time.Minute)
	simulated.expect("ninja/fast")
}
