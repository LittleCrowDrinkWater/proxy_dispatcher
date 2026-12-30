package monitor

import (
	"slices"
	"testing"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func (simulated *simulation) change(policy settings.Policy, automatic []string, manual ...string) {
	simulated.test.Helper()
	plan := simulated.plan(policy, automatic...)
	plan.Selection.Manual = mustSelect(simulated.test, manual...)
	if err := simulated.monitor.Configure(simulated.test.Context(), "global", plan); err != nil {
		simulated.test.Fatal(err)
	}
}

func (simulated *simulation) plan(policy settings.Policy, automatic ...string) scope.Plan {
	simulated.test.Helper()
	return scope.Plan{Policy: policy, Sensitivity: settings.SensitivityStandard, Selection: scope.Selection{Automatic: mustSelect(simulated.test, automatic...)}}
}

func TestExcludedOutletIsLeftAtOnce(test *testing.T) {
	for _, isPinned := range []bool{false, true} {
		simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
		simulated.run(10 * time.Minute)
		simulated.expect("ninja/fast")
		if isPinned {
			simulated.pin("ninja/fast")
		}
		simulated.closed = nil
		simulated.change(settings.PolicySticky, []string{"airport"})
		simulated.expect("airport/b")
		latest := simulated.published.Events[0]
		if latest.Reason != "current_outlet_excluded" || latest.EndedPin != isPinned || simulated.published.Services[0].IsPinned {
			test.Errorf("unexpected event %+v", latest)
		}
		if !slices.Equal(simulated.closed, []string{"airport/b"}) {
			test.Errorf("connections stay on the excluded outlet: %q", simulated.closed)
		}
	}
}

func TestExcludedOutletIsKeptUntilAReplacementIsFound(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja")
	simulated.run(time.Minute)
	simulated.change(settings.PolicySticky, []string{"airport"})
	// 机场的节点还没有检测过
	simulated.expect("ninja/fast")
	simulated.run(time.Second)
	simulated.expect("airport/b")
	if simulated.countEvents(status.EventDisappeared) != 0 {
		test.Error("the excluded outlet is reported as missing")
	}
}

func TestServiceIsRejectedWhenNothingReplacesAnExcludedOutlet(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.setSource("airport", broken)
	simulated.run(10 * time.Minute)
	simulated.change(settings.PolicySticky, []string{"airport"})
	simulated.run(time.Minute)
	simulated.expect(mihomo.RejectOutlet)
	simulated.setSource("airport", working)
	simulated.run(5 * time.Minute)
	simulated.expect("airport/b")
}

func TestExcludedDirectIsNeverKept(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "direct")
	simulated.run(time.Minute)
	simulated.expect("direct")
	simulated.change(settings.PolicySticky, []string{"airport"})
	simulated.expect(mihomo.RejectOutlet)
	simulated.run(time.Second)
	simulated.expect("airport/b")
}

func TestChangingSettingsKeepsAnAllowedOutlet(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "airport")
	simulated.run(10 * time.Minute)
	simulated.expect("airport/b")
	simulated.change(settings.PolicySticky, []string{"ninja", "airport"})
	simulated.run(time.Hour)
	simulated.expect("airport/b")
	simulated.change(settings.PolicyPreferOrder, []string{"ninja", "airport"})
	simulated.expect("airport/b")
	simulated.run(20 * time.Minute)
	simulated.expect("ninja/fast")

	simulated.pin("ninja/slow")
	simulated.change(settings.PolicyPreferOrder, []string{"ninja", "airport"}, "ninja:slow")
	simulated.run(20 * time.Minute)
	simulated.expect("ninja/slow")
	if err := simulated.monitor.Release(test.Context(), "global"); err != nil {
		test.Fatal(err)
	}
	simulated.expect("ninja/fast")
}

func TestAddedServiceIsUsableAtOnce(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(time.Minute)
	added := settings.ServiceSettings{Name: "video", Policy: settings.PolicySticky}
	if err := simulated.monitor.AddService(test.Context(), added, simulated.plan(settings.PolicySticky, "airport")); err != nil {
		test.Fatal(err)
	}
	group := mihomo.ServiceGroupName("video")
	simulated.run(time.Second)
	if simulated.selected[group] != "airport/b" || len(simulated.published.Services) != 2 {
		test.Errorf("unexpected outlet %q of %d services", simulated.selected[group], len(simulated.published.Services))
	}
	simulated.setSource("airport", broken)
	simulated.run(time.Minute)
	if simulated.selected[group] != mihomo.RejectOutlet {
		test.Errorf("the added service is not watched, it uses %q", simulated.selected[group])
	}
	simulated.closed = nil
	if err := simulated.monitor.RemoveService(test.Context(), "video"); err != nil {
		test.Fatal(err)
	}
	if len(simulated.published.Services) != 1 || !slices.Equal(simulated.closed, []string{""}) {
		test.Errorf("the service was not removed, closed %q", simulated.closed)
	}
	simulated.run(time.Minute)
	simulated.expect("ninja/fast")
}

func TestAddedServiceDoesNotInheritAnOldSelection(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja")
	group := mihomo.ServiceGroupName("video")
	// mihomo 记住了同名服务以前的选择
	simulated.selected[group] = "direct"
	added := settings.ServiceSettings{Name: "video", Policy: settings.PolicySticky}
	if err := simulated.monitor.AddService(test.Context(), added, simulated.plan(settings.PolicySticky, "ninja")); err != nil {
		test.Fatal(err)
	}
	if simulated.selected[group] != mihomo.RejectOutlet {
		test.Errorf("the new service starts with %q", simulated.selected[group])
	}
}

func TestRenamedServiceKeepsItsOutlet(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(time.Minute)
	added := settings.ServiceSettings{Name: "video", Policy: settings.PolicySticky}
	if err := simulated.monitor.AddService(test.Context(), added, simulated.plan(settings.PolicySticky, "airport", "ninja")); err != nil {
		test.Fatal(err)
	}
	if err := simulated.monitor.Pin(test.Context(), "video", "airport/a"); err != nil {
		test.Fatal(err)
	}
	old, renamed := mihomo.ServiceGroupName("video"), mihomo.ServiceGroupName("films")
	if err := simulated.monitor.Suspend(test.Context(), "video"); err != nil {
		test.Fatal(err)
	}
	if simulated.selected[old] != mihomo.RejectOutlet {
		test.Errorf("a later service of the same name starts with %q", simulated.selected[old])
	}
	simulated.closed = nil
	if err := simulated.monitor.RenameService(test.Context(), "video", "films"); err != nil {
		test.Fatal(err)
	}
	service := simulated.published.Services[1]
	if simulated.selected[renamed] != "airport/a" || service.Name != "films" || service.Current != "airport/a" || !service.IsPinned {
		test.Errorf("unexpected service %+v using %q", service, simulated.selected[renamed])
	}
	if simulated.saved["films"] != (Selection{Outlet: "airport/a", IsPinned: true}) || !slices.Equal(simulated.closed, []string{""}) {
		test.Errorf("saved %+v, closed %q", simulated.saved, simulated.closed)
	}
}

func TestNewSettingsAreSearchedWithoutWaiting(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "airport")
	simulated.setSource("airport", broken)
	simulated.run(time.Minute)
	simulated.expect(mihomo.RejectOutlet)
	simulated.monitor.services[0].futileSearchAt = simulated.clock
	simulated.change(settings.PolicySticky, []string{"ninja"})
	simulated.run(time.Second)
	simulated.expect("ninja/fast")
}

func TestExcludedOutletNeedsAttention(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(10 * time.Minute)
	if simulated.monitor.needsAttention() {
		test.Fatal("a healthy outlet needs attention")
	}
	simulated.monitor.Prepare("global", simulated.plan(settings.PolicySticky, "airport"))
	if !simulated.monitor.needsAttention() {
		test.Error("the excluded outlet is kept until the next regular round")
	}
}
