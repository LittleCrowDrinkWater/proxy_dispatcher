package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

type tunScenario struct {
	configured *settings.Settings
	host       *simulatedHost
	// hasOtherTun 模拟其他程序的虚拟网卡
	hasOtherTun atomic.Bool
}

func newTunScenario(test *testing.T) *tunScenario {
	configured := newIntegrationSettings(test)
	return &tunScenario{configured: configured, host: &simulatedHost{configured: configured}}
}

func (scenario *tunScenario) newDispatcher(test *testing.T) *Dispatcher {
	dispatcher := newTestDispatcher(test, scenario.configured)
	dispatcher.host = scenario.host
	dispatcher.findAdapter = func() (platform.DefaultAdapter, error) {
		if scenario.hasOtherTun.Load() {
			return platform.DefaultAdapter{Name: "other-tun", IsVirtual: true}, nil
		}
		return platform.DefaultAdapter{Name: "WLAN"}, nil
	}
	return dispatcher
}

func (scenario *tunScenario) run(test *testing.T, whenReady func(dispatcher *Dispatcher)) {
	test.Helper()
	dispatcher := scenario.newDispatcher(test)
	ctx, cancel := context.WithCancel(test.Context())
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- dispatcher.Run(ctx) }()
	waitUntil(test, "the dispatcher is running", func() bool { return dispatcher.Snapshot().Phase == status.PhaseRunning })
	whenReady(dispatcher)
	cancel()
	if err := <-finished; err != nil {
		test.Errorf("dispatcher returned an error: %v", err)
	}
	if err := ensurePortIsFree(scenario.configured.ListenPort); err != nil {
		test.Errorf("the core is still running: %v", err)
	}
}

func (scenario *tunScenario) expect(test *testing.T, dispatcher *Dispatcher, state status.TunState) {
	test.Helper()
	waitUntil(test, "the tun is "+string(state), func() bool { return dispatcher.Snapshot().Tun.State == state })
	waitUntil(test, "traffic goes through the client", func() bool {
		return fetch(test, scenario.configured, "www.proxied.test") == "through client to www.proxied.test:80"
	})
}

func TestTunSurvivesCrashesAndRestarts(test *testing.T) {
	test.Parallel()
	scenario := newTunScenario(test)
	scenario.run(test, func(dispatcher *Dispatcher) {
		scenario.expect(test, dispatcher, status.TunOff)
		if err := dispatcher.SetTun(test.Context(), true); err != nil {
			test.Fatal(err)
		}
		scenario.expect(test, dispatcher, status.TunOn)
		crashed := recordedProcessID(scenario.configured)
		killCore(test, crashed)
		waitUntil(test, "a new elevated core is running", func() bool { return scenario.host.launches.Load() == 2 })
		scenario.expect(test, dispatcher, status.TunOn)
	})
	scenario.run(test, func(dispatcher *Dispatcher) {
		scenario.expect(test, dispatcher, status.TunOn)
		if launches := scenario.host.launches.Load(); launches != 3 {
			test.Errorf("the tun must be on from the start, got %d launches", launches)
		}
		if err := dispatcher.SetTun(test.Context(), false); err != nil {
			test.Fatal(err)
		}
		scenario.expect(test, dispatcher, status.TunOff)
	})
	scenario.run(test, func(dispatcher *Dispatcher) {
		scenario.expect(test, dispatcher, status.TunOff)
	})
}

func TestElevatedCoreLeftByACrashIsReplaced(test *testing.T) {
	test.Parallel()
	scenario := newTunScenario(test)
	abandoned := scenario.newDispatcher(test)
	if err := abandoned.tun.want(true); err != nil {
		test.Fatal(err)
	}
	if err := abandoned.prepare(test.Context()); err != nil {
		test.Fatal(err)
	}
	if err := abandoned.startCore(test.Context()); err != nil {
		test.Fatal(err)
	}
	scenario.run(test, func(dispatcher *Dispatcher) {
		scenario.expect(test, dispatcher, status.TunOn)
		select {
		case <-abandoned.process.Done():
		default:
			test.Error("the leftover core is still running")
		}
	})
}

func TestTunFailureKeepsTheProxyWorking(test *testing.T) {
	test.Parallel()
	scenario := newTunScenario(test)
	scenario.run(test, func(dispatcher *Dispatcher) {
		scenario.host.refusal = status.ErrElevationRefused
		if err := dispatcher.SetTun(test.Context(), true); !errors.Is(err, status.ErrElevationRefused) {
			test.Errorf("unexpected error %v", err)
		}
		scenario.host.refusal = nil
		scenario.expect(test, dispatcher, status.TunOff)

		scenario.host.isBroken.Store(true)
		if err := dispatcher.SetTun(test.Context(), true); err == nil {
			test.Error("the failure must be reported")
		}
		scenario.expect(test, dispatcher, status.TunFailed)

		scenario.host.isBroken.Store(false)
		if err := dispatcher.SetTun(test.Context(), true); err != nil {
			test.Fatal(err)
		}
		scenario.expect(test, dispatcher, status.TunOn)
		scenario.host.isBroken.Store(true)
		killCore(test, recordedProcessID(scenario.configured))
		scenario.expect(test, dispatcher, status.TunFailed)
	})
}

func TestTunWaitsForOtherTunsToClose(test *testing.T) {
	test.Parallel()
	scenario := newTunScenario(test)
	scenario.run(test, func(dispatcher *Dispatcher) {
		scenario.hasOtherTun.Store(true)
		if err := dispatcher.SetTun(test.Context(), true); !errors.Is(err, status.ErrTunConflict) {
			test.Errorf("unexpected error %v", err)
		}
		if tun := dispatcher.Snapshot().Tun; tun != (status.Tun{State: status.TunOff, OtherAdapter: "other-tun"}) {
			test.Errorf("unexpected tun %+v", tun)
		}
		scenario.hasOtherTun.Store(false)
		if err := dispatcher.SetTun(test.Context(), true); err != nil {
			test.Fatal(err)
		}
	})
	scenario.hasOtherTun.Store(true)
	scenario.run(test, func(dispatcher *Dispatcher) {
		scenario.expect(test, dispatcher, status.TunWaiting)
		scenario.hasOtherTun.Store(false)
		scenario.expect(test, dispatcher, status.TunOn)
	})
}
