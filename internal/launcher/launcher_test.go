package launcher

import (
	"errors"
	"slices"
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
)

type fakeSystem struct {
	clock       time.Time
	isListening bool
	hasProcess  bool
	startError  error
	starts      int
}

func newFakeLauncher(system *fakeSystem) *Launcher {
	created := New(settings.LaunchSettings{Command: "client.exe"}, 1)
	created.now = func() time.Time { return system.clock }
	created.isListening = func(int) (bool, error) { return system.isListening, nil }
	created.isExecutableRunning = func(string) (bool, error) { return system.hasProcess, nil }
	created.start = func(string, []string) error {
		system.starts++
		return system.startError
	}
	return created
}

func TestRunningClientIsNotStartedAgain(test *testing.T) {
	for name, system := range map[string]*fakeSystem{"listening": {isListening: true}, "still starting": {hasProcess: true}} {
		created := newFakeLauncher(system)
		for _, check := range []func() (State, error){created.Ensure, created.Revive} {
			if state, err := check(); state != StateRunning || err != nil || system.starts != 0 {
				test.Errorf("%s: unexpected state %q, error %v, starts %d", name, state, err, system.starts)
			}
		}
	}
}

func TestStoppedClientIsStartedAfterAWhile(test *testing.T) {
	system := &fakeSystem{clock: time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC), isListening: true}
	created := newFakeLauncher(system)
	revive := func(count int) []State {
		var states []State
		for range count {
			state, err := created.Revive()
			if err != nil {
				test.Fatal(err)
			}
			states = append(states, state)
			system.clock = system.clock.Add(time.Minute)
		}
		return states
	}
	revive(1)
	system.isListening = false
	if states := revive(2); !slices.Equal(states, []State{StateMissing, StateStarted}) {
		test.Errorf("it may be updating and must get some time first, got %v", states)
	}
	if states := revive(6); !slices.Equal(states, []State{StateMissing, StateMissing, StateMissing, StateMissing, StateStarted, StateMissing}) {
		test.Errorf("a client that keeps exiting must be started less often, got %v", states)
	}
	system.isListening = true
	revive(1)
	system.isListening = false
	if states := revive(1); states[0] != StateMissing {
		test.Errorf("the waiting time must start over after a recovery, got %v", states)
	}
}

func TestFailedStartIsReported(test *testing.T) {
	system := &fakeSystem{startError: errors.New("file not found")}
	if state, err := newFakeLauncher(system).Ensure(); state != StateMissing || !errors.Is(err, system.startError) {
		test.Errorf("unexpected state %q, error %v", state, err)
	}
}
