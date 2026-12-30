package monitor

import (
	"slices"
	"strings"
	"testing"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func TestReorderedSourcesTakeEffectAtOnce(test *testing.T) {
	for _, policy := range []settings.Policy{settings.PolicyPreferOrder, settings.PolicySticky} {
		test.Run(string(policy), func(test *testing.T) {
			simulated := newSimulation(test, policy, "ninja", "airport")
			simulated.run(10 * time.Minute)
			simulated.expect("ninja/fast")
			simulated.monitor.ReorderSources([]string{"airport", "ninja"})
			if !simulated.published.Services[0].IsReordering {
				test.Error("the page does not tell that the change is still being applied")
			}
			simulated.run(time.Second)
			simulated.expect("airport/b")
			if simulated.published.Services[0].IsReordering {
				test.Error("the page still tells that the change is being applied")
			}
			if latest := simulated.published.Events[0]; latest.Reason != "source_order_changed" {
				test.Errorf("unexpected event %+v", latest)
			}
			if len(simulated.closed) != 0 {
				test.Errorf("connections that still work were closed: %v", simulated.closed)
			}
			simulated.monitor.ReorderSources(nil)
			simulated.run(time.Second)
			simulated.expect("ninja/fast")
		})
	}
}

func TestReorderingSkipsOutletsThatDoNotWork(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.conditions["airport/b"] = flaky
	simulated.monitor.ReorderSources([]string{"airport", "ninja"})
	simulated.run(time.Second)
	simulated.expect("airport/a")

	simulated = newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.setSource("airport", broken)
	simulated.monitor.ReorderSources([]string{"airport", "ninja"})
	simulated.run(2 * time.Minute)
	simulated.expect("ninja/fast")
	if simulated.monitor.services[0].isReordered {
		test.Error("the search for a better source never ends")
	}
	// 之后来源恢复了，sticky 仍然不失效就不换
	simulated.setSource("airport", working)
	simulated.run(4 * time.Hour)
	simulated.expect("ninja/fast")
	simulated.setSource("ninja", broken)
	simulated.run(time.Minute)
	simulated.expect("airport/b")
}

func TestReorderingKeepsThePin(test *testing.T) {
	simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.pin("ninja/slow")
	simulated.monitor.ReorderSources([]string{"airport", "ninja"})
	simulated.run(10 * time.Minute)
	simulated.expect("ninja/slow")
	if err := simulated.monitor.Release(test.Context(), "global"); err != nil {
		test.Fatal(err)
	}
	simulated.expect("airport/b")
}

func TestReorderingDoesNotMoveBetweenDirectAndSources(test *testing.T) {
	simulated := newClaudeSimulation(test, settings.PolicySticky, "SG")
	simulated.run(time.Minute)
	simulated.expect("direct")
	simulated.monitor.ReorderSources([]string{"airport", "ninja"})
	simulated.run(time.Minute)
	simulated.expect("direct")

	simulated.conditions[outlet.DirectName] = broken
	simulated.run(5 * time.Minute)
	simulated.expect("airport/b")
	simulated.conditions[outlet.DirectName] = working
	simulated.run(5 * time.Minute)
	simulated.monitor.ReorderSources([]string{"ninja", "airport"})
	simulated.run(5 * time.Minute)
	simulated.expect("airport/b")
}

func TestReorderingWaitsUntilTheNetworkIsBack(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.isOffline = true
	simulated.monitor.ReorderSources([]string{"airport", "ninja"})
	simulated.run(time.Minute)
	simulated.expect("ninja/fast")
	simulated.isOffline = false
	simulated.run(time.Minute)
	simulated.expect("airport/b")
	if switches := simulated.countEvents(status.EventSwitched); switches != 2 {
		test.Errorf("expected the first choice and one change, got %d switches", switches)
	}
}

func TestArrange(test *testing.T) {
	cases := map[string]struct{ configured, order, expected string }{
		"no order":                 {"direct airport ninja", "", "direct airport ninja"},
		"direct keeps its place":   {"direct airport ninja", "ninja airport", "direct ninja airport"},
		"direct in the middle":     {"airport direct ninja", "ninja airport", "ninja direct airport"},
		"rules of the same source": {"airport:日本 ninja airport:美国", "airport ninja", "airport:日本 airport:美国 ninja"},
		"source without a place":   {"links ninja airport", "airport ninja", "airport ninja links"},
		"only one source":          {"direct", "ninja airport", "direct"},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			var arranged []string
			for _, selector := range arrange(mustSelect(test, strings.Fields(testCase.configured)...), strings.Fields(testCase.order)) {
				text := selector.Source
				if selector.Pattern != nil {
					text += ":" + selector.Pattern.String()
				}
				arranged = append(arranged, text)
			}
			if !slices.Equal(arranged, strings.Fields(testCase.expected)) {
				test.Errorf("expected %q, got %q", testCase.expected, arranged)
			}
		})
	}
}

func TestOnlyServicesWithAnotherOrderAreMoved(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(time.Minute)
	simulated.setSource("ninja", broken)
	simulated.run(time.Minute)
	simulated.expect("airport/b")
	simulated.setSource("ninja", working)
	simulated.run(5 * time.Minute)
	simulated.monitor.ReorderSources([]string{"ninja", "airport"})
	if simulated.published.Services[0].IsReordering {
		test.Error("the order of this service is the same as before")
	}
	simulated.run(5 * time.Minute)
	simulated.expect("airport/b")
}
