package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"proxy_dispatcher/internal/settings"
)

func TestLaunchedClientOutlivesTheProgramUntilTheSessionEnds(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(2)
	if err != nil {
		test.Fatal(err)
	}
	address := "http://" + localAddress(ports[0])
	configured.Sources[0] = settings.SourceSettings{
		Name: "client", Type: settings.SourceTypeLocalProxy, Client: settings.ClientNinja,
		Endpoint: fmt.Sprintf("socks5://127.0.0.1:%d", ports[1]), ClientAddress: address,
		Launch: settings.LaunchSettings{
			Command:   copyTestProgram(test, "simulated ninja.exe"),
			Arguments: []string{simulatedNinjaRole, strconv.Itoa(ports[0]), strconv.Itoa(ports[1])},
		},
	}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Outlets: []string{"client:日本"}}}
	test.Cleanup(func() { stopSimulatedNinja(address) })

	run := func(cause error) *simulatedNinja {
		ctx, cancel := context.WithCancelCause(test.Context())
		defer cancel(nil)
		dispatcher := newTestDispatcher(test, configured)
		finished := make(chan error, 1)
		go func() { finished <- dispatcher.Run(ctx) }()
		waitUntil(test, "the node of the launched client is used", func() bool { return fetch(test, configured, "www.example.test") == launchedNode })
		cancel(cause)
		if err := <-finished; err != nil {
			test.Errorf("dispatcher returned an error: %v", err)
		}
		return inspectSimulatedNinja(test, address)
	}
	first := run(nil)
	if !slices.Equal(first.Modifications, []string{"tun/enable"}) {
		test.Errorf("the client must get its tun back and keep running after a normal exit: %v", first.Modifications)
	}
	second := run(ErrSessionEnding)
	if second.ProcessID != first.ProcessID {
		test.Error("the running client was started a second time")
	}
	if !slices.Equal(second.Modifications, []string{"tun/enable", "kernel/stop"}) {
		test.Errorf("the client must restore its system settings when the session ends: %v", second.Modifications)
	}
}

func TestInterruptedStartIsNotAnError(test *testing.T) {
	test.Parallel()
	ctx, cancel := context.WithCancel(test.Context())
	cancel()
	if err := newTestDispatcher(test, newIntegrationSettings(test)).Run(ctx); err != nil {
		test.Errorf("an exit requested during the start must be quiet, got %v", err)
	}
}
