package monitor

import (
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
)

func (simulated *simulation) shownDelay(name string) int64 {
	for _, described := range simulated.published.Outlets {
		if described.Name == name {
			return described.DelayMilliseconds
		}
	}
	return -1
}

func TestOneOddDelayDoesNotMatter(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(5 * time.Minute)
	simulated.delays["ninja/slow"] = 5 * time.Second
	for before := simulated.measured; simulated.measured == before; {
		simulated.run(time.Second)
	}
	simulated.delays["ninja/slow"] = 300 * time.Millisecond
	if shown := simulated.shownDelay("ninja/slow"); shown != 300 {
		test.Errorf("a single odd value changed the delay to %d", shown)
	}
	simulated.delays["ninja/slow"] = 800 * time.Millisecond
	simulated.run(15 * time.Minute)
	if shown := simulated.shownDelay("ninja/slow"); shown != 800 {
		test.Errorf("a lasting change is not visible, got %d", shown)
	}
}

func TestMissedDelayIsMeasuredAgainSoon(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.run(5 * time.Minute)
	simulated.conditions["ninja/slow"] = broken
	for !simulated.monitor.tracker.Status("ninja/slow").HasMissed() {
		simulated.run(time.Second)
	}
	if simulated.shownDelay("ninja/slow") == 0 {
		test.Error("one missed answer makes the outlet look dead")
	}
	simulated.conditions["ninja/slow"] = working
	simulated.run(2 * time.Minute)
	if simulated.monitor.tracker.Status("ninja/slow").HasMissed() {
		test.Error("the outlet was not measured again")
	}
}

func TestDeadNodesAreMeasuredLessOften(test *testing.T) {
	simulated := newSimulation(test, settings.PolicySticky, "ninja", "airport")
	simulated.setSource("airport", broken)
	simulated.run(10 * time.Minute)
	before := simulated.measured
	simulated.run(2 * time.Hour)
	// 两个正常的节点和直连每 200 秒左右一次，两个没有响应的每 10 分钟一次
	if perHour := (simulated.measured - before) / 2; perHour > 75 {
		test.Errorf("%d measurements per hour", perHour)
	}
	simulated.setSource("airport", working)
	simulated.run(15 * time.Minute)
	if simulated.monitor.tracker.Status("airport/a").IsUnresponsive() {
		test.Error("a node that answers again is still shown as dead")
	}
}
