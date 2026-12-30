package app

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func subjectsOf(alerts []alert) []string {
	var subjects []string
	for _, current := range alerts {
		subjects = append(subjects, current.subject)
	}
	return subjects
}

func TestOnlyProblemsTheUserMustSolveAreReported(test *testing.T) {
	rejected := []status.Service{{Name: "claude", Current: "a"}, {Name: "global"}}
	sources := []status.Source{{Name: "airport"}}
	cases := map[string]struct {
		snapshot status.Snapshot
		expected []string
	}{
		"nothing wrong":       {status.Snapshot{Phase: status.PhaseRunning, Sources: sources, Services: rejected[:1]}, nil},
		"service without one": {status.Snapshot{Phase: status.PhaseRunning, Sources: sources, Services: rejected}, []string{"service global"}},
		"no source yet":       {status.Snapshot{Phase: status.PhaseRunning, Services: rejected}, nil},
		"still starting":      {status.Snapshot{Phase: status.PhaseChecking, Sources: sources, Services: rejected}, nil},
		"offline":             {status.Snapshot{Phase: status.PhaseRunning, IsOffline: true, Sources: sources, Services: rejected}, nil},
		"tun waits":           {status.Snapshot{Phase: status.PhaseRunning, Tun: status.Tun{State: status.TunWaiting}}, nil},
		"tun failed":          {status.Snapshot{Phase: status.PhaseRunning, IsOffline: true, Tun: status.Tun{State: status.TunFailed}}, []string{"tun"}},
		"port is taken":       {status.Snapshot{Phase: status.PhaseStarting, ListenPortConflict: &status.PortConflict{Port: 17900, Program: "a.exe"}}, []string{"listen_port"}},
	}
	for name, testCase := range cases {
		if subjects := subjectsOf(collectAlerts(testCase.snapshot)); !slices.Equal(subjects, testCase.expected) {
			test.Errorf("%s: unexpected alerts %q", name, subjects)
		}
	}
	alerts := collectAlerts(cases["port is taken"].snapshot)
	if !strings.Contains(alerts[0].text, "17900") || !strings.Contains(alerts[0].text, "a.exe") {
		test.Errorf("the text does not say what to do: %q", alerts[0].text)
	}
}

func TestEachProblemIsReportedOnce(test *testing.T) {
	tracker := newAlertTracker()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	service, tun := alert{subject: "service", patience: 30 * time.Second}, alert{subject: "tun"}
	steps := []struct {
		after    time.Duration
		alerts   []alert
		expected []string
	}{
		{0, []alert{service}, nil},
		{29 * time.Second, []alert{service}, nil},
		{30 * time.Second, []alert{service, tun}, []string{"service", "tun"}},
		{2 * time.Hour, []alert{service, tun}, nil},
		// 恢复之后马上又失效，还没有过足够长的时间
		{2*time.Hour + time.Second, nil, nil},
		{3 * time.Hour, []alert{service}, nil},
		{3*time.Hour + 10*time.Second, nil, nil},
		{3*time.Hour + 20*time.Second, []alert{service}, nil},
		{3*time.Hour + 49*time.Second, []alert{service}, nil},
		{3*time.Hour + 50*time.Second, []alert{service}, []string{"service"}},
		{3*time.Hour + 51*time.Second, nil, nil},
		{3*time.Hour + 52*time.Second, []alert{service}, nil},
		{3*time.Hour + 30*time.Minute, []alert{service}, nil},
		{4*time.Hour + 50*time.Second, []alert{service}, []string{"service"}},
	}
	for _, step := range steps {
		if subjects := subjectsOf(tracker.due(step.alerts, start.Add(step.after))); !slices.Equal(subjects, step.expected) {
			test.Errorf("after %v: expected %q, got %q", step.after, step.expected, subjects)
		}
	}
}

func TestTheUserIsNotifiedWhenNoOutletWorks(test *testing.T) {
	// 在外面创建：它带有监听端口的测试服务器，会让模拟的时间停住
	dispatcher := newTestDispatcher(test, &settings.Settings{DataDir: test.TempDir()})
	synctest.Test(test, func(test *testing.T) {
		dispatcher.published.Store(&status.Snapshot{Phase: status.PhaseRunning, Sources: []status.Source{{Name: "airport"}}, Services: []status.Service{{Name: "global"}, {Name: "video"}}})
		ctx, stop := context.WithCancel(test.Context())
		var texts []string
		finished := make(chan struct{})
		go func() {
			defer close(finished)
			dispatcher.watchAlerts(ctx, func(_, text string) { texts = append(texts, text) })
		}()
		time.Sleep(29 * time.Second)
		synctest.Wait()
		if len(texts) != 0 {
			test.Errorf("notified too early: %q", texts)
		}
		time.Sleep(5 * time.Minute)
		stop()
		<-finished
		if len(texts) != 1 || !strings.Contains(texts[0], "global") || !strings.Contains(texts[0], "video") {
			test.Errorf("expected one notification about both services, got %q", texts)
		}
	})
}
