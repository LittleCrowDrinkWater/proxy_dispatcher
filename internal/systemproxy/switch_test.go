package systemproxy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"proxy_dispatcher/internal/status"
)

const ourAddress = "127.0.0.1:17900"

var (
	// 自动检测和自动配置脚本同时启用，恢复时不能丢失
	original = Settings{Flags: 13, Server: "10.1.1.1:3128", Bypass: "intranet.example"}
	other    = Settings{Flags: 3, Server: "127.0.0.1:7890", Bypass: "<local>"}
)

// start 模拟程序启动，recordPath 相同就表示重新启动。
func start(test *testing.T, access Access, address, recordPath string) *Switch {
	test.Helper()
	created := NewWithAccess(access, address, recordPath)
	if err := created.Load(); err != nil {
		test.Fatal(err)
	}
	return created
}

func newRecordPath(test *testing.T) string {
	return filepath.Join(test.TempDir(), "system_proxy.json")
}

func succeed(test *testing.T, err error) {
	test.Helper()
	if err != nil {
		test.Fatal(err)
	}
}

func closeSwitch(test *testing.T, proxySwitch *Switch) {
	test.Helper()
	_, err := proxySwitch.Close()
	succeed(test, err)
}

func expectSettings(test *testing.T, memory *memoryAccess, expected Settings) {
	test.Helper()
	if memory.current != expected {
		test.Fatalf("expected settings %+v, got %+v", expected, memory.current)
	}
}

func expectState(test *testing.T, proxySwitch *Switch, state status.SystemProxyState, server string) {
	test.Helper()
	if described := proxySwitch.State(); described != (status.SystemProxy{State: state, Server: server}) {
		test.Fatalf("expected state %s with server %q, got %+v", state, server, described)
	}
}

func resume(test *testing.T, proxySwitch *Switch, expected bool) {
	test.Helper()
	if isOn, err := proxySwitch.Resume(); err != nil || isOn != expected {
		test.Fatalf("expected resuming to answer %t, got %t and error %v", expected, isOn, err)
	}
}

func TestTurningOffRestoresTheOriginalSettings(test *testing.T) {
	memory, recordPath := &memoryAccess{current: original}, newRecordPath(test)
	proxySwitch := start(test, memory, ourAddress, recordPath)
	expectState(test, proxySwitch, status.SystemProxyOff, "")
	succeed(test, proxySwitch.TurnOn())
	expectState(test, proxySwitch, status.SystemProxyOn, ourAddress)
	expectSettings(test, memory, Settings{Flags: 3, Server: ourAddress, Bypass: bypassList()})
	succeed(test, proxySwitch.TurnOn())
	succeed(test, proxySwitch.TurnOff())
	expectSettings(test, memory, original)
	expectState(test, proxySwitch, status.SystemProxyOff, "")

	restarted := start(test, memory, ourAddress, recordPath)
	resume(test, restarted, false)
	closeSwitch(test, restarted)
	expectSettings(test, memory, original)
}

func TestExitRestoresAndNextStartTurnsOnAgain(test *testing.T) {
	memory, recordPath := &memoryAccess{current: original}, newRecordPath(test)
	for range 2 {
		proxySwitch := start(test, memory, ourAddress, recordPath)
		if isOn, _ := proxySwitch.Resume(); !isOn {
			succeed(test, proxySwitch.TurnOn())
		}
		expectState(test, proxySwitch, status.SystemProxyOn, ourAddress)
		closeSwitch(test, proxySwitch)
		expectSettings(test, memory, original)
		if err := proxySwitch.TurnOn(); !errors.Is(err, status.ErrNotReady) {
			test.Fatalf("turning on after closing must be refused, got %v", err)
		}
	}
	// 启动途中就退出时，开关的状态也要保留
	closeSwitch(test, start(test, memory, ourAddress, recordPath))
	resume(test, start(test, memory, ourAddress, recordPath), true)
}

func TestCrashKeepsTheOriginalSettings(test *testing.T) {
	const changedAddress = "127.0.0.1:18000"
	for name, address := range map[string]string{"same port": ourAddress, "changed port": changedAddress} {
		for _, isResumed := range []bool{true, false} {
			test.Run(name, func(test *testing.T) {
				memory, recordPath := &memoryAccess{current: original}, newRecordPath(test)
				succeed(test, start(test, memory, ourAddress, recordPath).TurnOn())

				restarted := start(test, memory, address, recordPath)
				expectState(test, restarted, status.SystemProxyOn, ourAddress)
				if isResumed {
					resume(test, restarted, true)
					expectState(test, restarted, status.SystemProxyOn, address)
				}
				closeSwitch(test, restarted)
				expectSettings(test, memory, original)
			})
		}
	}
}

func TestPausedProxyIsTurnedOnAgain(test *testing.T) {
	memory, recordPath := &memoryAccess{current: original}, newRecordPath(test)
	succeed(test, start(test, memory, ourAddress, recordPath).TurnOn())

	restarted := start(test, memory, ourAddress, recordPath)
	isRestored, err := restarted.Pause()
	succeed(test, err)
	expectSettings(test, memory, original)
	if !isRestored {
		test.Error("the original settings were restored")
	}
	resume(test, restarted, true)
	expectState(test, restarted, status.SystemProxyOn, ourAddress)
	closeSwitch(test, restarted)
	expectSettings(test, memory, original)
}

func TestLaterChangesByOthersAreKept(test *testing.T) {
	memory, recordPath := &memoryAccess{current: original}, newRecordPath(test)
	proxySwitch := start(test, memory, ourAddress, recordPath)
	succeed(test, proxySwitch.TurnOn())
	memory.current = other
	expectState(test, proxySwitch, status.SystemProxyReplaced, other.Server)
	closeSwitch(test, proxySwitch)
	expectSettings(test, memory, other)
	resume(test, start(test, memory, ourAddress, recordPath), false)
	expectSettings(test, memory, other)
}

func TestTurningOnAgainRemembersTheOtherProgram(test *testing.T) {
	memory := &memoryAccess{current: original}
	proxySwitch := start(test, memory, ourAddress, newRecordPath(test))
	succeed(test, proxySwitch.TurnOn())
	memory.current = other
	succeed(test, proxySwitch.TurnOn())
	expectState(test, proxySwitch, status.SystemProxyOn, ourAddress)
	succeed(test, proxySwitch.TurnOff())
	expectSettings(test, memory, other)
	expectState(test, proxySwitch, status.SystemProxyOff, other.Server)
}

func TestSettingsWithoutRecordAreOnlySwitchedOff(test *testing.T) {
	written := Settings{Flags: 2, Server: ourAddress, Bypass: "mine.example"}
	expected := Settings{Flags: 1, Server: ourAddress, Bypass: "mine.example"}
	for name, content := range map[string]string{"written by the user": "", "damaged record": "{"} {
		test.Run(name, func(test *testing.T) {
			memory, recordPath := &memoryAccess{current: written}, newRecordPath(test)
			if content != "" {
				succeed(test, os.WriteFile(recordPath, []byte(content), 0o600))
			}
			// 启动失败的实例不能改动别的实例正在使用的设置
			closeSwitch(test, start(test, memory, ourAddress, recordPath))
			expectSettings(test, memory, written)

			proxySwitch := start(test, memory, ourAddress, recordPath)
			resume(test, proxySwitch, true)
			closeSwitch(test, proxySwitch)
			expectSettings(test, memory, expected)
		})
	}
}

func TestFailureToTurnOnChangesNothing(test *testing.T) {
	errDenied := errors.New("access denied")
	cases := map[string]struct {
		memory   *memoryAccess
		expected error
	}{
		"write fails":              {&memoryAccess{current: original, writeError: errDenied}, errDenied},
		"managed by administrator": {&memoryAccess{current: original, isManaged: true}, status.ErrSystemProxyManaged},
		"read fails":               {&memoryAccess{current: original, readError: errDenied}, errDenied},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			memory, recordPath := testCase.memory, newRecordPath(test)
			proxySwitch := start(test, memory, ourAddress, recordPath)
			if err := proxySwitch.TurnOn(); !errors.Is(err, testCase.expected) {
				test.Fatalf("expected error %v, got %v", testCase.expected, err)
			}
			expectSettings(test, memory, original)
			resume(test, start(test, memory, ourAddress, recordPath), false)
		})
	}
}

func TestUnsupportedSystemIsReported(test *testing.T) {
	proxySwitch := start(test, &memoryAccess{readError: errors.ErrUnsupported}, ourAddress, newRecordPath(test))
	expectState(test, proxySwitch, status.SystemProxyUnavailable, "")
	if err := proxySwitch.TurnOn(); !errors.Is(err, errors.ErrUnsupported) {
		test.Fatalf("expected an unsupported error, got %v", err)
	}
	resume(test, proxySwitch, false)
	closeSwitch(test, proxySwitch)
}
