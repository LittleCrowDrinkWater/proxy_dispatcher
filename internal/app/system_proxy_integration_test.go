package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"testing"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/systemproxy"
)

var originalProxy = systemproxy.Settings{Flags: 1, Server: "10.1.1.1:3128", Bypass: "<local>"}

func newTestSystemProxy(memory *memoryAccess, configured *settings.Settings) *systemproxy.Switch {
	return systemproxy.NewWithAccess(memory, localAddress(configured.ListenPort), filepath.Join(configured.DataDir, "system_proxy.json"))
}

func TestSystemProxyFollowsTheProgram(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	entrance := localAddress(configured.ListenPort)
	memory := &memoryAccess{current: originalProxy}
	isEntranceOpen := false
	memory.onWrite = func() {
		connection, err := net.Dial("tcp", entrance)
		if isEntranceOpen = err == nil; isEntranceOpen {
			connection.Close()
		}
	}
	run := func(whenReady func(dispatcher *Dispatcher)) {
		dispatcher := newTestDispatcher(test, configured)
		dispatcher.systemProxy = newTestSystemProxy(memory, configured)
		if err := dispatcher.SetSystemProxy(test.Context(), true); !errors.Is(err, status.ErrNotReady) {
			test.Errorf("turning on before the start must be refused, got %v", err)
		}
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
		if restored, _ := memory.Read(); restored != originalProxy || !isEntranceOpen {
			test.Errorf("the original settings must return while the entrance is still open: open %t, settings %+v", isEntranceOpen, restored)
		}
	}

	run(func(dispatcher *Dispatcher) {
		if proxy := dispatcher.Snapshot().SystemProxy; proxy.State != status.SystemProxyOff {
			test.Errorf("the system proxy must be off by default, got %+v", proxy)
		}
		call(test, configured, http.MethodPut, "/api/system_proxy", `{"is_on":true}`, http.StatusNoContent, nil)
		if proxy := fetchStatus(test, configured).SystemProxy; proxy != (status.SystemProxy{State: status.SystemProxyOn, Server: entrance}) {
			test.Errorf("unexpected system proxy %+v", proxy)
		}
	})
	run(func(dispatcher *Dispatcher) {
		waitUntil(test, "the system proxy is on again", func() bool { return dispatcher.Snapshot().SystemProxy.State == status.SystemProxyOn })
		call(test, configured, http.MethodPut, "/api/system_proxy", `{"is_on":false}`, http.StatusNoContent, nil)
	})
	run(func(dispatcher *Dispatcher) {
		if proxy := dispatcher.Snapshot().SystemProxy; proxy.State != status.SystemProxyOff {
			test.Errorf("a system proxy turned off by the user must stay off, got %+v", proxy)
		}
	})
}

func TestFailedStartRestoresTheSystemProxyLeftByACrash(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	memory := &memoryAccess{current: originalProxy}
	if err := newTestSystemProxy(memory, configured).TurnOn(); err != nil {
		test.Fatal(err)
	}
	configured.Core.Path = filepath.Join(configured.DataDir, "missing.exe")
	dispatcher := newTestDispatcher(test, configured)
	dispatcher.systemProxy = newTestSystemProxy(memory, configured)
	if err := dispatcher.Run(test.Context()); err == nil {
		test.Fatal("expected the start to fail")
	}
	if restored, _ := memory.Read(); restored != originalProxy {
		test.Errorf("unexpected settings %+v", restored)
	}
}
