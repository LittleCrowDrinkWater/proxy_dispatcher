package schedule

import (
	"testing"
	"time"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/settings"
)

func TestIncidentsOfOneRoundCountOnce(test *testing.T) {
	tracker := NewTracker()
	tracker.RecordVerdict("node", probe.VerdictUnreachable, testNow)
	before := tracker.Status("node")
	tracker.RecordVerdict("node", probe.VerdictUnstable, testNow.Add(5*time.Second))
	if status := tracker.Status("node"); status.Incidents(testNow) != 1 || status.IsUnreliable(settings.SensitivityStandard, testNow) {
		test.Error("the check right after a failure was counted as another incident")
	}
	later := testNow.Add(5 * time.Minute)
	tracker.RecordVerdict("node", probe.VerdictHealthy, later)
	tracker.RecordVerdict("node", probe.VerdictUnreachable, later)
	if !tracker.Status("node").IsUnreliable(settings.SensitivityStandard, later) {
		test.Error("two incidents within a few minutes were tolerated")
	}
	if tracker.Status("node").IsUnreliable(settings.SensitivityStandard, later.Add(unreliableWindow)) {
		test.Error("old incidents still make the outlet unreliable")
	}
	tracker.Restore("node", before)
	if incidents := tracker.Status("node").Incidents(later); incidents != 1 {
		test.Errorf("the restored record has %d incidents", incidents)
	}
	tracker.RecordVerdict("node", probe.VerdictUnreachable, testNow.Add(2*recordMemory))
	if incidents := tracker.Status("node").Incidents(testNow.Add(2 * recordMemory)); incidents != 1 {
		test.Errorf("forgotten incidents are still counted: %d", incidents)
	}
}

func TestDelayIsTheMedianOfRecentSamples(test *testing.T) {
	cases := map[string]struct {
		samples      []time.Duration
		expected     time.Duration
		hasMissed    bool
		unresponsive bool
	}{
		"one odd value":      {[]time.Duration{150, 1247, 149}, 150, false, false},
		"two odd values":     {[]time.Duration{150, 1188, 160, 1166, 149}, 160, false, false},
		"only recent values": {[]time.Duration{900, 900, 900, 150, 160, 155, 170, 165}, 160, false, false},
		"stopped answering":  {[]time.Duration{150, 160, 0, 0, 0}, 0, false, true},
		"missed once":        {[]time.Duration{150, 160, 0}, 150, true, false},
		"answers again":      {[]time.Duration{0, 0, 170}, 170, false, false},
		"never answered":     {[]time.Duration{0, 0, 0}, 0, false, true},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			tracker := NewTracker()
			for _, sample := range testCase.samples {
				tracker.RecordDelay("node", sample, testNow)
			}
			status := tracker.Status("node")
			if status.Delay != testCase.expected || status.HasMissed() != testCase.hasMissed || status.IsUnresponsive() != testCase.unresponsive {
				test.Errorf("unexpected status %+v", status)
			}
		})
	}
}

func TestRankConsidersHistoryAndSpeed(test *testing.T) {
	const ms = time.Millisecond
	incidents := func(count int) trackRecord {
		var record trackRecord
		for i := range count {
			record = append(record, testNow.Add(-time.Hour-time.Duration(i)*time.Minute))
		}
		return record
	}
	cases := map[string]struct {
		first, second Status
		expected      string
	}{
		"lower delay":             {Status{Delay: 120 * ms}, Status{Delay: 170 * ms}, "first"},
		"failed several times":    {Status{Delay: 120 * ms, record: incidents(3)}, Status{Delay: 170 * ms}, "second"},
		"slow download":           {Status{Delay: 120 * ms, Load: 1500 * ms, LoadedAt: testNow}, Status{Delay: 170 * ms}, "second"},
		"slow download long ago":  {Status{Delay: 120 * ms, Load: 1500 * ms, LoadedAt: testNow.Add(-2 * loadMemory)}, Status{Delay: 170 * ms}, "first"},
		"fast download":           {Status{Delay: 120 * ms}, Status{Delay: 170 * ms, Load: 150 * ms, LoadedAt: testNow}, "second"},
		"missed the latest delay": {Status{Delay: 120 * ms, samples: delaySamples{120 * ms, 0}}, Status{Delay: 900 * ms}, "second"},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			state := newState(settings.PolicyPreferOrder, "", map[string]Status{"first": testCase.first, "second": testCase.second})
			state.Candidates = []outlet.Candidate{{Outlet: outlet.Outlet{Name: "first"}}, {Outlet: outlet.Outlet{Name: "second"}}}
			if ranked := Rank(state); ranked[0].Name != testCase.expected {
				test.Errorf("expected %s to come first", testCase.expected)
			}
		})
	}
}
