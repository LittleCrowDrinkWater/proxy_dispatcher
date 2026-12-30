package app

import (
	"net/http"
	"path/filepath"
	"sync"
	"testing"

	"proxy_dispatcher/internal/settings"
)

func TestSpeedIsMeasuredOnRequest(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	_, first := startFakeClient(test, "first")
	_, second := startFakeClient(test, "second")
	configured.Sources = []settings.SourceSettings{first, second}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"first", "second"}}}
	start := func() func() {
		dispatcher := newTestDispatcher(test, configured)
		dispatcher.targets.SpeedURLs = []string{"http://speed.test/speed"}
		return runDispatcher(test, dispatcher)
	}
	stop := start()
	waitUntil(test, "the first client is used", func() bool { return fetch(test, configured, "any.test") == "first" })

	// 同时点两个出口，依次测完，都要有结果
	var group sync.WaitGroup
	for _, name := range []string{"first", "second"} {
		group.Go(func() {
			send(test, configured, http.MethodPost, "speed", `{"outlet":"`+name+`"}`, http.StatusNoContent)
		})
	}
	group.Wait()
	speeds := fetchStatus(test, configured).Speeds
	if len(speeds) != 2 || speeds["first"].BitsPerSecond <= 0 || speeds["second"].MeasuredAt.IsZero() {
		test.Errorf("unexpected speeds %+v", speeds)
	}
	send(test, configured, http.MethodPost, "speed", `{"outlet":"missing"}`, http.StatusNotFound)
	if answer := fetch(test, configured, "any.test"); answer != "first" {
		test.Errorf("measuring changed the outlet in use: %q", answer)
	}
	stop()
	stop = start()
	waitUntil(test, "the program works again", func() bool { return fetch(test, configured, "any.test") == "first" })
	stop()
	if archived, err := filepath.Glob(filepath.Join(configured.DataDir, LogDirectory, "core_*.log")); err != nil || len(archived) != 1 {
		test.Errorf("the log of the previous core was not kept: %v, %v", archived, err)
	}
}
