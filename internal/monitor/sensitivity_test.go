package monitor

import (
	"math/rand/v2"
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func (simulated *simulation) useSensitivity(sensitivity settings.Sensitivity) {
	simulated.test.Helper()
	service := simulated.monitor.services[0]
	plan := simulated.plan(service.policy)
	plan.Selection.Automatic = service.selectors
	plan.Sensitivity = sensitivity
	if err := simulated.monitor.Configure(simulated.test.Context(), "global", plan); err != nil {
		simulated.test.Fatal(err)
	}
}

func TestSensitivityDecidesWhetherOneGlitchMatters(test *testing.T) {
	for sensitivity, expected := range map[settings.Sensitivity]string{settings.SensitivityHigh: "ninja/slow", settings.SensitivityStandard: "ninja/fast", settings.SensitivityLow: "ninja/fast"} {
		simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
		simulated.useSensitivity(sensitivity)
		simulated.run(5 * time.Minute)
		simulated.expect("ninja/fast")
		if published := simulated.published.Services[0].Sensitivity; published != string(sensitivity) {
			test.Errorf("the page shows %q", published)
		}
		simulated.glitches["ninja/fast"] = 1
		simulated.round()
		simulated.expect(expected)
	}
}

// 稳定这一档要多失败一次才换，也只能多等几秒。
func TestStableServiceStillLeavesADeadOutletSoon(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.useSensitivity(settings.SensitivityLow)
	simulated.run(5 * time.Minute)
	simulated.conditions["ninja/fast"] = broken
	delay, err := simulated.monitor.Round(test.Context())
	if err != nil || delay != simulated.options.Timing.RetryDelay {
		test.Errorf("the next check waits %v, %v", delay, err)
	}
	simulated.expect("ninja/fast")
	simulated.clock = simulated.clock.Add(delay)
	simulated.round()
	simulated.expect("ninja/slow")
}

// 所有节点都偶尔出故障时，越灵敏换得越多，但不能变成不停地换。
func TestSensitiveServiceDoesNotSwitchEndlessly(test *testing.T) {
	const day = 24 * time.Hour
	switches := make(map[settings.Sensitivity]int)
	for _, sensitivity := range []settings.Sensitivity{settings.SensitivityHigh, settings.SensitivityStandard, settings.SensitivityLow} {
		simulated := newSimulation(test, settings.PolicyPreferOrder, "ninja", "airport")
		simulated.useSensitivity(sensitivity)
		random := rand.New(rand.NewPCG(1, 2))
		end := simulated.clock.Add(day)
		for simulated.clock.Before(end) {
			for _, name := range []string{"ninja/fast", "ninja/slow", "airport/a", "airport/b"} {
				if random.Float64() < 0.02 {
					simulated.glitches[name] = 1
				}
			}
			current := simulated.current()
			simulated.run(30 * time.Second)
			if simulated.current() != current {
				switches[sensitivity]++
			}
		}
		if simulated.countEvents(status.EventRejected) != 0 {
			test.Errorf("%s: requests were rejected although every outlet works most of the time", sensitivity)
		}
	}
	test.Logf("switches in a day: %v", switches)
	if switches[settings.SensitivityHigh] <= switches[settings.SensitivityStandard] || switches[settings.SensitivityStandard] <= switches[settings.SensitivityLow] {
		test.Errorf("a higher sensitivity must switch more often: %v", switches)
	}
}
