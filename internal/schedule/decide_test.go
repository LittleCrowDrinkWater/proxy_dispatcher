package schedule

import (
	"testing"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/settings"
)

var testNow = time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)

func newState(policy settings.Policy, current string, statuses map[string]Status) State {
	tracker := NewTracker()
	tracker.statuses = statuses
	return State{
		Policy:      policy,
		Sensitivity: settings.SensitivityStandard,
		Current:     current,
		Candidates: []outlet.Candidate{
			{Outlet: outlet.Outlet{Name: "first"}, Tier: 0},
			{Outlet: outlet.Outlet{Name: "second"}, Tier: 1},
		},
		Tracker: tracker,
		Now:     testNow,
	}
}

func healthyFor(duration, delay time.Duration) Status {
	return Status{Verdict: probe.VerdictHealthy, HealthySince: testNow.Add(-duration), CheckedAt: testNow, Delay: delay, ScreenedAt: testNow}
}

func failed(verdict probe.Verdict, failures int) Status {
	return Status{Verdict: verdict, Failures: failures, CheckedAt: testNow, Delay: time.Millisecond, ScreenedAt: testNow}
}

func TestDecide(test *testing.T) {
	const slow, fast = 200 * time.Millisecond, 100 * time.Millisecond
	stale := healthyFor(time.Hour, fast)
	stale.CheckedAt = testNow.Add(-freshnessLimit - time.Second)
	partial := healthyFor(time.Hour, fast)
	partial.IsPartial = true
	cases := map[string]struct {
		policy    settings.Policy
		current   string
		statuses  map[string]Status
		exhausted bool
		switched  time.Duration
		expected  Decision
	}{
		"outlet missing a site is replaced": {settings.PolicyPreferOrder, "first", map[string]Status{"first": partial, "second": healthyFor(0, fast)}, false, time.Hour, Decision{ActionSwitch, "second", ReasonPartial}},
		"partial beats unstable":            {settings.PolicyPreferOrder, "first", map[string]Status{"first": failed(probe.VerdictUnstable, 2), "second": partial}, true, time.Hour, Decision{ActionSwitch, "second", ReasonUnstable}},
		"partial current is kept":           {settings.PolicyPreferOrder, "first", map[string]Status{"first": partial, "second": partial}, true, time.Hour, Decision{Action: ActionKeep}},
		"one failure is tolerated":          {settings.PolicyPreferOrder, "first", map[string]Status{"first": failed(probe.VerdictUnreachable, 1), "second": healthyFor(time.Hour, fast)}, false, time.Hour, Decision{Action: ActionKeep}},
		"second failure switches":           {settings.PolicySticky, "first", map[string]Status{"first": failed(probe.VerdictNotProxied, 2), "second": healthyFor(0, fast)}, false, 0, Decision{ActionSwitch, "second", ReasonFailed}},
		"stale result is not enough":        {settings.PolicyPreferOrder, "first", map[string]Status{"first": failed(probe.VerdictUnreachable, 2), "second": stale}, false, time.Hour, Decision{Action: ActionSearch, Reason: ReasonFailed}},
		"degraded current is kept":          {settings.PolicyPreferOrder, "first", map[string]Status{"first": failed(probe.VerdictDegraded, 9), "second": failed(probe.VerdictUnreachable, 9)}, true, time.Hour, Decision{Action: ActionKeep}},
		"degraded beats rejecting":          {settings.PolicyPreferOrder, "first", map[string]Status{"first": failed(probe.VerdictNotProxied, 2), "second": failed(probe.VerdictDegraded, 9)}, true, time.Hour, Decision{ActionSwitch, "second", ReasonFailed}},
		"unstable outlet is replaced":       {settings.PolicySticky, "first", map[string]Status{"first": failed(probe.VerdictUnstable, 2), "second": healthyFor(0, fast)}, false, 0, Decision{ActionSwitch, "second", ReasonUnstable}},
		"unstable beats rejecting":          {settings.PolicyPreferOrder, "first", map[string]Status{"first": failed(probe.VerdictUnreachable, 2), "second": failed(probe.VerdictUnstable, 9)}, true, time.Hour, Decision{ActionSwitch, "second", ReasonFailed}},
		"unstable current is kept":          {settings.PolicyPreferOrder, "first", map[string]Status{"first": failed(probe.VerdictUnstable, 9), "second": failed(probe.VerdictUnstable, 9)}, true, time.Hour, Decision{Action: ActionKeep}},
		"bypassing outlets are rejected":    {settings.PolicyPreferOrder, "first", map[string]Status{"first": failed(probe.VerdictNotProxied, 2), "second": failed(probe.VerdictNotProxied, 9)}, true, time.Hour, Decision{Action: ActionReject, Reason: ReasonFailed}},
		"preferred after observation":       {settings.PolicyPreferOrder, "second", map[string]Status{"first": healthyFor(5*time.Minute, slow), "second": healthyFor(time.Hour, fast)}, false, time.Hour, Decision{ActionSwitch, "first", ReasonPreferred}},
		"preferred before observation":      {settings.PolicyPreferOrder, "second", map[string]Status{"first": healthyFor(5*time.Minute-time.Second, slow), "second": healthyFor(time.Hour, fast)}, false, time.Hour, Decision{Action: ActionKeep}},
		"preferred right after a switch":    {settings.PolicyPreferOrder, "second", map[string]Status{"first": healthyFor(time.Hour, slow), "second": healthyFor(time.Hour, fast)}, false, time.Second, Decision{Action: ActionKeep}},
		"sticky never returns":              {settings.PolicySticky, "second", map[string]Status{"first": healthyFor(time.Hour, fast), "second": healthyFor(time.Hour, slow)}, false, time.Hour, Decision{Action: ActionKeep}},
		"clearly faster":                    {settings.PolicyLowestLatency, "first", map[string]Status{"first": healthyFor(time.Hour, slow), "second": healthyFor(time.Hour, fast)}, false, time.Hour, Decision{ActionSwitch, "second", ReasonFaster}},
		"fast enough already":               {settings.PolicyLowestLatency, "first", map[string]Status{"first": healthyFor(time.Hour, 60*time.Millisecond), "second": healthyFor(time.Hour, 20*time.Millisecond)}, false, time.Hour, Decision{Action: ActionKeep}},
		"restored but not checked yet":      {settings.PolicyPreferOrder, "second", map[string]Status{}, false, time.Hour, Decision{Action: ActionKeep}},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			state := newState(testCase.policy, testCase.current, testCase.statuses)
			state.Exhausted = testCase.exhausted
			state.NeedsEverySite = true
			state.LastSwitch = testNow.Add(-testCase.switched)
			if decision := Decide(state); decision != testCase.expected {
				test.Fatalf("expected %+v, got %+v", testCase.expected, decision)
			}
		})
	}
}

func TestSensitivityDecidesHowSoonToSwitch(test *testing.T) {
	const fast = 100 * time.Millisecond
	incidents := func(count int) Status {
		status := healthyFor(time.Hour, fast)
		for i := range count {
			status.record = append(status.record, testNow.Add(-time.Duration(9-i)*time.Minute))
		}
		return status
	}
	healthy := healthyFor(time.Hour, fast)
	cases := []struct {
		name                   string
		policy                 settings.Policy
		current                string
		statuses               map[string]Status
		switched               time.Duration
		high, standard, stable bool
	}{
		{"one failure", settings.PolicySticky, "first", map[string]Status{"first": failed(probe.VerdictUnreachable, 1), "second": healthy}, time.Hour, false, false, false},
		{"two failures", settings.PolicySticky, "first", map[string]Status{"first": failed(probe.VerdictUnreachable, 2), "second": healthy}, time.Hour, true, true, false},
		{"three failures", settings.PolicySticky, "first", map[string]Status{"first": failed(probe.VerdictUnreachable, 3), "second": healthy}, time.Hour, true, true, true},
		{"one incident", settings.PolicySticky, "first", map[string]Status{"first": incidents(1), "second": healthy}, time.Hour, true, false, false},
		{"two incidents", settings.PolicySticky, "first", map[string]Status{"first": incidents(2), "second": healthy}, time.Hour, true, true, false},
		{"four incidents", settings.PolicySticky, "first", map[string]Status{"first": incidents(4), "second": healthy}, time.Hour, true, true, true},
		{"preferred for 2 minutes", settings.PolicyPreferOrder, "second", map[string]Status{"first": healthyFor(2*time.Minute, fast), "second": healthy}, time.Hour, true, false, false},
		{"preferred for 5 minutes", settings.PolicyPreferOrder, "second", map[string]Status{"first": healthyFor(5*time.Minute, fast), "second": healthy}, time.Hour, true, true, false},
		{"preferred for 30 minutes", settings.PolicyPreferOrder, "second", map[string]Status{"first": healthyFor(30*time.Minute, fast), "second": healthy}, time.Hour, true, true, true},
		{"switched 5 minutes ago", settings.PolicyPreferOrder, "second", map[string]Status{"first": healthy, "second": healthy}, 5 * time.Minute, true, true, false},
		{"20% faster", settings.PolicyLowestLatency, "first", map[string]Status{"first": healthyFor(time.Hour, 200*time.Millisecond), "second": healthyFor(time.Hour, 160*time.Millisecond)}, time.Hour, true, false, false},
		{"30% faster", settings.PolicyLowestLatency, "first", map[string]Status{"first": healthyFor(time.Hour, 200*time.Millisecond), "second": healthyFor(time.Hour, 140*time.Millisecond)}, time.Hour, true, true, false},
		{"50% faster", settings.PolicyLowestLatency, "first", map[string]Status{"first": healthyFor(time.Hour, 200*time.Millisecond), "second": healthyFor(time.Hour, 100*time.Millisecond)}, time.Hour, true, true, true},
	}
	for _, testCase := range cases {
		for sensitivity, expected := range map[settings.Sensitivity]bool{settings.SensitivityHigh: testCase.high, settings.SensitivityStandard: testCase.standard, settings.SensitivityLow: testCase.stable} {
			state := newState(testCase.policy, testCase.current, testCase.statuses)
			state.Sensitivity = sensitivity
			state.LastSwitch = testNow.Add(-testCase.switched)
			if decision := Decide(state); (decision.Action == ActionSwitch) != expected {
				test.Errorf("%s, %s: unexpected decision %+v", testCase.name, sensitivity, decision)
			}
		}
	}
}

func TestInterruptedChecksDoNotCountAsContinuous(test *testing.T) {
	tracker := NewTracker()
	tracker.RecordVerdict("node", probe.VerdictUnreachable, testNow)
	later := testNow.Add(freshnessLimit + time.Minute)
	tracker.RecordVerdict("node", probe.VerdictUnreachable, later)
	if failures := tracker.Status("node").Failures; failures != 1 {
		test.Errorf("failures far apart must not add up, got %d", failures)
	}
	tracker.RecordVerdict("node", probe.VerdictHealthy, later)
	tracker.RecordVerdict("node", probe.VerdictHealthy, later.Add(time.Minute))
	if since := tracker.Status("node").HealthySince; !since.Equal(later) {
		test.Errorf("unexpected start of the healthy period: %v", since)
	}
	resumed := later.Add(time.Hour)
	tracker.RecordVerdict("node", probe.VerdictHealthy, resumed)
	if since := tracker.Status("node").HealthySince; !since.Equal(resumed) {
		test.Errorf("the healthy period must restart after a gap: %v", since)
	}
}
