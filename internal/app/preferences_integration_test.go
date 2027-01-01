package app

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

// restartingProgram 模拟主程序：保存设置后用新的对象重新开始。
type restartingProgram struct {
	memory  *memoryAccess
	starts  atomic.Int32
	current atomic.Pointer[Dispatcher]
	// adjust 在每次开始之前调用
	adjust func(start int32, dispatcher *Dispatcher)
}

func startProgram(test *testing.T, configured *settings.Settings, program *restartingProgram) {
	test.Helper()
	if program.memory == nil {
		program.memory = &memoryAccess{current: originalProxy}
	}
	ctx, cancel := context.WithCancel(test.Context())
	finished := make(chan error, 1)
	go func() {
		finished <- RunWithRestarts(ctx, configured, func(configured *settings.Settings) *Dispatcher {
			dispatcher := newTestDispatcher(test, configured)
			dispatcher.systemProxy = newTestSystemProxy(program.memory, dispatcher.settings)
			if program.adjust != nil {
				program.adjust(program.starts.Load()+1, dispatcher)
			}
			program.starts.Add(1)
			program.current.Store(dispatcher)
			return dispatcher
		})
	}()
	test.Cleanup(func() {
		cancel()
		if err := <-finished; err != nil {
			test.Errorf("the program returned an error: %v", err)
		}
	})
}

func (program *restartingProgram) isRunning(start int32) bool {
	return program.starts.Load() == start && program.current.Load().Snapshot().Phase == status.PhaseRunning
}

func newPortSettings(test *testing.T) (configured *settings.Settings, spare []int) {
	test.Helper()
	configured = newIntegrationSettings(test)
	ports, err := allocatePorts(3)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	return configured, ports[1:]
}

func encode(test *testing.T, values settings.Preferences) string {
	test.Helper()
	content, err := json.Marshal(values)
	if err != nil {
		test.Fatal(err)
	}
	return string(content)
}

func occupy(test *testing.T, port int) (release func()) {
	test.Helper()
	listener, err := net.Listen("tcp", localAddress(port))
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { listener.Close() })
	return func() { listener.Close() }
}

func TestSavedPortsAreUsedAfterRestarting(test *testing.T) {
	test.Parallel()
	configured, spare := newPortSettings(test)
	program := &restartingProgram{}
	startProgram(test, configured, program)
	waitUntil(test, "the program is running", func() bool { return program.isRunning(1) })
	call(test, configured, http.MethodPut, "/api/system_proxy", `{"is_on":true}`, http.StatusNoContent, nil)
	call(test, configured, http.MethodPut, "/api/services/global/outlet", `{"outlet":"client"}`, http.StatusNoContent, nil)

	values := configured.Preferences()
	values.ListenPort, values.WebPort = spare[0], spare[1]
	call(test, configured, http.MethodPut, "/api/preferences", encode(test, values), http.StatusNoContent, nil)
	waitUntil(test, "the program is running again", func() bool { return program.isRunning(2) })

	moved := *configured
	moved.ListenPort, moved.WebPort = spare[0], spare[1]
	if body := fetch(test, &moved, "proxied.test"); body != "through client to proxied.test:80" {
		test.Errorf("the new entrance does not work: %q", body)
	}
	for _, port := range []int{configured.ListenPort, configured.WebPort} {
		if err := ensurePortIsFree(port); err != nil {
			test.Errorf("the former port is still in use: %v", err)
		}
	}
	waitUntil(test, "the system proxy follows", func() bool {
		return fetchStatus(test, &moved).SystemProxy == status.SystemProxy{State: status.SystemProxyOn, Server: localAddress(spare[0])}
	})
	services := fetchStatus(test, &moved).Services
	if index := slices.IndexFunc(services, func(service status.Service) bool { return service.Name == "global" }); services[index].Current != "client" || !services[index].IsPinned {
		test.Errorf("the pinned outlet was lost: %+v", services[index])
	}
	var described status.Preferences
	call(test, &moved, http.MethodGet, "/api/preferences", "", http.StatusOK, &described)
	if described.Values.ListenPort != spare[0] || described.Configured.ListenPort != configured.ListenPort || described.Failure != "" {
		test.Errorf("unexpected description %+v", described)
	}

	call(test, &moved, http.MethodDelete, "/api/preferences", "", http.StatusNoContent, nil)
	waitUntil(test, "the configured ports are used again", func() bool { return program.isRunning(3) })
	if port := fetchStatus(test, configured).ListenPort; port != configured.ListenPort {
		test.Errorf("unexpected port %d", port)
	}
}

func TestPortsCanBeSwapped(test *testing.T) {
	test.Parallel()
	configured, _ := newPortSettings(test)
	program := &restartingProgram{}
	startProgram(test, configured, program)
	waitUntil(test, "the program is running", func() bool { return program.isRunning(1) })
	values := configured.Preferences()
	values.ListenPort, values.WebPort = values.WebPort, values.ListenPort
	call(test, configured, http.MethodPut, "/api/preferences", encode(test, values), http.StatusNoContent, nil)
	waitUntil(test, "the program is running again", func() bool { return program.isRunning(2) })
	if snapshot := program.current.Load().Snapshot(); snapshot.ListenPort != configured.WebPort || snapshot.PageConflict != nil {
		test.Errorf("unexpected snapshot %+v", snapshot)
	}
}

func TestTunIsOpenedAgainAfterRestarting(test *testing.T) {
	test.Parallel()
	configured, spare := newPortSettings(test)
	program := &restartingProgram{}
	startProgram(test, configured, program)
	waitUntil(test, "the program is running", func() bool { return program.isRunning(1) })
	call(test, configured, http.MethodPut, "/api/tun", `{"is_on":true}`, http.StatusNoContent, nil)
	values := configured.Preferences()
	values.ListenPort = spare[0]
	call(test, configured, http.MethodPut, "/api/preferences", encode(test, values), http.StatusNoContent, nil)
	waitUntil(test, "the tun is on again", func() bool {
		return program.isRunning(2) && program.current.Load().Snapshot().Tun.State == status.TunOn
	})
}

func TestSettingsWaitForOtherChangesOfTheCore(test *testing.T) {
	test.Parallel()
	configured, spare := newPortSettings(test)
	program := &restartingProgram{}
	startProgram(test, configured, program)
	waitUntil(test, "the program is running", func() bool { return program.isRunning(1) })
	dispatcher := program.current.Load()
	values := configured.Preferences()
	values.ListenPort = spare[0]
	dispatcher.coreChange.Lock()
	if err := dispatcher.SavePreferences(test.Context(), values); !errors.Is(err, status.ErrNotReady) {
		test.Errorf("expected the settings to be refused, got %v", err)
	}
	dispatcher.coreChange.Unlock()
	if err := dispatcher.SavePreferences(test.Context(), values); err != nil {
		test.Fatal(err)
	}
	if err := dispatcher.SetTun(test.Context(), true); !errors.Is(err, status.ErrNotReady) {
		test.Errorf("a program that is restarting must not accept changes, got %v", err)
	}
}

func TestUnusableSettingsLeaveTheProxyAlone(test *testing.T) {
	test.Parallel()
	configured, spare := newPortSettings(test)
	program := &restartingProgram{adjust: func(_ int32, dispatcher *Dispatcher) {
		dispatcher.ipDatabase.Address = "http://127.0.0.1:1/geoip.metadb"
	}}
	startProgram(test, configured, program)
	waitUntil(test, "the program is running", func() bool { return program.isRunning(1) })
	before := recordedProcessID(configured)
	occupy(test, spare[0])
	for problem, change := range map[settings.Problem]func(values *settings.Preferences){
		settings.ProblemListenPortTaken:    func(values *settings.Preferences) { values.ListenPort = spare[0] },
		settings.ProblemWebPortTaken:       func(values *settings.Preferences) { values.WebPort = spare[0] },
		settings.ProblemServerInvalid:      func(values *settings.Preferences) { values.DirectDNS = []string{"dns.example"} },
		settings.ProblemGeoDatabaseMissing: func(values *settings.Preferences) { values.ChinaDirect = true },
	} {
		values := configured.Preferences()
		change(&values)
		dispatcher := program.current.Load()
		if err := dispatcher.SavePreferences(test.Context(), values); !errors.Is(err, problem) {
			test.Errorf("expected %q, got %v", problem, err)
		}
	}
	// 本程序检查不出来、mihomo 才会拒绝的内容
	values := configured.Preferences()
	values.DirectDNS = []string{"fe80::1%WLAN"}
	if err := program.current.Load().SavePreferences(test.Context(), values); err == nil || !strings.Contains(err.Error(), "do not work") {
		test.Errorf("expected the core to refuse the settings, got %v", err)
	}
	if program.starts.Load() != 1 || recordedProcessID(configured) != before {
		test.Error("the running proxy was disturbed")
	}
	if store := loadPreferences(filepath.Join(configured.DataDir, "preferences.json"), configured); store.effective != configured {
		test.Error("refused settings must not be saved")
	}
}

func TestOccupiedEntranceCanBeChangedOnThePage(test *testing.T) {
	test.Parallel()
	configured, spare := newPortSettings(test)
	occupy(test, configured.ListenPort)
	program := &restartingProgram{}
	startProgram(test, configured, program)
	waitUntil(test, "the page reports the conflict", func() bool {
		dispatcher := program.current.Load()
		return dispatcher != nil && dispatcher.Snapshot().ListenPortConflict != nil
	})
	if conflict := fetchStatus(test, configured).ListenPortConflict; conflict.Port != configured.ListenPort || !strings.HasSuffix(conflict.Program, ".exe") {
		test.Errorf("unexpected conflict %+v", conflict)
	}
	values := configured.Preferences()
	call(test, configured, http.MethodPut, "/api/preferences", encode(test, values), http.StatusUnprocessableEntity, nil)
	values.ListenPort = spare[0]
	call(test, configured, http.MethodPut, "/api/preferences", encode(test, values), http.StatusNoContent, nil)
	waitUntil(test, "the program is running", func() bool { return program.isRunning(2) })
	if conflict := fetchStatus(test, configured).ListenPortConflict; conflict != nil {
		test.Errorf("the conflict is over, got %+v", conflict)
	}
}

func TestProgramContinuesWhenThePortIsReleased(test *testing.T) {
	test.Parallel()
	configured, _ := newPortSettings(test)
	// 上次运行时打开了系统代理，然后异常退出
	program := &restartingProgram{memory: &memoryAccess{current: originalProxy}}
	if err := newTestSystemProxy(program.memory, configured).TurnOn(); err != nil {
		test.Fatal(err)
	}
	release := occupy(test, configured.ListenPort)
	startProgram(test, configured, program)
	waitUntil(test, "the page reports the conflict", func() bool {
		dispatcher := program.current.Load()
		return dispatcher != nil && dispatcher.Snapshot().ListenPortConflict != nil
	})
	if current, _ := program.memory.Read(); current != originalProxy {
		test.Errorf("the system proxy must not point to the other program: %+v", current)
	}
	release()
	waitUntil(test, "the program is running", func() bool { return program.isRunning(1) })
	waitUntil(test, "the system proxy is on again", func() bool { return program.current.Load().Snapshot().SystemProxy.State == status.SystemProxyOn })
	if conflict := fetchStatus(test, configured).ListenPortConflict; conflict != nil {
		test.Errorf("the conflict is over, got %+v", conflict)
	}
}

func TestPageOpensOnAnotherPortWhenItsPortIsOccupied(test *testing.T) {
	test.Parallel()
	configured, spare := newPortSettings(test)
	occupy(test, configured.WebPort)
	program := &restartingProgram{}
	startProgram(test, configured, program)
	waitUntil(test, "the program is running", func() bool { return program.starts.Load() == 1 && program.isRunning(1) })
	temporary := *configured
	temporary.WebPort = program.current.Load().pagePort
	if conflict := fetchStatus(test, &temporary).PageConflict; conflict == nil || conflict.Port != configured.WebPort {
		test.Fatalf("unexpected conflict %+v", conflict)
	}
	values := configured.Preferences()
	values.WebPort = spare[0]
	call(test, &temporary, http.MethodPut, "/api/preferences", encode(test, values), http.StatusNoContent, nil)
	waitUntil(test, "the program is running again", func() bool { return program.isRunning(2) })
	temporary.WebPort = spare[0]
	if conflict := fetchStatus(test, &temporary).PageConflict; conflict != nil {
		test.Errorf("the conflict is over, got %+v", conflict)
	}
}

func TestFormerSettingsReturnWhenTheNewOnesDoNotStart(test *testing.T) {
	test.Parallel()
	configured, spare := newPortSettings(test)
	program := &restartingProgram{adjust: func(start int32, dispatcher *Dispatcher) {
		if start == 2 {
			dispatcher.options.ConfigPath = filepath.Join(configured.DataDir, "missing", "core_config.yaml")
		}
	}}
	startProgram(test, configured, program)
	waitUntil(test, "the program is running", func() bool { return program.isRunning(1) })
	values := configured.Preferences()
	values.ListenPort = spare[0]
	call(test, configured, http.MethodPut, "/api/preferences", encode(test, values), http.StatusNoContent, nil)
	waitUntil(test, "the program is running with the former settings", func() bool { return program.isRunning(3) })
	var described status.Preferences
	call(test, configured, http.MethodGet, "/api/preferences", "", http.StatusOK, &described)
	if described.Values.ListenPort != configured.ListenPort || described.Failure == "" {
		test.Errorf("expected the former port and a reason, got %+v", described)
	}
}
