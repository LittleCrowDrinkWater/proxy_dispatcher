package elevation

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/platform"
)

const (
	simulatedHostRole     = "simulated_host"
	simulatedCoreRole     = "-d"
	simulatedCoreLifetime = time.Minute
	eventTimeout          = 10 * time.Second
)

// TestMain 让测试程序在带有特定参数时扮演宿主进程，或者由宿主启动的 mihomo。
func TestMain(tests *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == simulatedCoreRole {
		time.Sleep(simulatedCoreLifetime)
		os.Exit(0)
	}
	if len(os.Args) > 2 && os.Args[1] == simulatedHostRole {
		if RunHost(os.Args[0], os.Args[2], slog.New(slog.DiscardHandler)) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(tests.Run())
}

type runningCore struct {
	*Core
	dataDir string
	host    *exec.Cmd
}

func startSimulatedCore(test *testing.T) runningCore {
	test.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	started := runningCore{dataDir: test.TempDir()}
	started.host = exec.Command(os.Args[0], simulatedHostRole, started.dataDir)
	started.Core, err = StartCore(test.Context(), started.dataDir, port, func(context.Context) error { return started.host.Start() })
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() {
		started.Stop(0)
		_ = started.host.Wait()
	})
	return started
}

func (started runningCore) coreProcessID(test *testing.T) int {
	test.Helper()
	content, err := os.ReadFile(mihomo.NewProcessOptions("", started.dataDir).RecordPath)
	if err != nil {
		test.Fatal(err)
	}
	var record mihomo.ProcessRecord
	if err := json.Unmarshal(content, &record); err != nil {
		test.Fatal(err)
	}
	return record.ProcessID
}

func expectDone(test *testing.T, core *Core) {
	test.Helper()
	select {
	case <-core.Done():
	case <-time.After(eventTimeout):
		test.Fatal("the core is still reported as running")
	}
}

func TestStopEndsTheCoreAndTheHost(test *testing.T) {
	test.Parallel()
	started := startSimulatedCore(test)
	processID := started.coreProcessID(test)
	select {
	case <-started.Done():
		test.Fatal("the core must keep running")
	case <-time.After(200 * time.Millisecond):
	}
	started.Stop(time.Second)
	expectDone(test, started.Core)
	if !platform.WaitForExit(processID, eventTimeout) {
		test.Error("the core is still running")
	}
	if err := started.host.Wait(); err != nil {
		test.Errorf("the host must exit normally, got %v", err)
	}
	if _, err := os.Stat(requestPath(started.dataDir)); !errors.Is(err, fs.ErrNotExist) {
		test.Errorf("the request must be removed, got %v", err)
	}
}

func TestCrashedCoreIsNoticed(test *testing.T) {
	test.Parallel()
	started := startSimulatedCore(test)
	process, err := os.FindProcess(started.coreProcessID(test))
	if err != nil {
		test.Fatal(err)
	}
	if err := process.Kill(); err != nil {
		test.Fatal(err)
	}
	expectDone(test, started.Core)
	if started.ExitError() == nil {
		test.Error("the reason is missing")
	}
}

func TestKilledHostTakesTheCoreWithIt(test *testing.T) {
	test.Parallel()
	started := startSimulatedCore(test)
	processID := started.coreProcessID(test)
	if err := started.host.Process.Kill(); err != nil {
		test.Fatal(err)
	}
	expectDone(test, started.Core)
	if !platform.WaitForExit(processID, eventTimeout) {
		test.Error("the core outlived its host, nobody could stop it")
	}
}

func TestLeftoverHostIsStopped(test *testing.T) {
	test.Parallel()
	started := startSimulatedCore(test)
	processID := started.coreProcessID(test)
	if hasStopped, err := StopLeftover(started.dataDir); err != nil || !hasStopped {
		test.Fatalf("expected the host to be stopped, got %t, %v", hasStopped, err)
	}
	if !platform.WaitForExit(processID, eventTimeout) {
		test.Error("the core is still running")
	}
	if hasStopped, err := StopLeftover(started.dataDir); err != nil || hasStopped {
		test.Errorf("nothing is left, got %t, %v", hasStopped, err)
	}
}

func TestOtherProgramsCannotControlTheHost(test *testing.T) {
	test.Parallel()
	started := startSimulatedCore(test)
	stranger := Request{Port: started.request.Port, Secret: "guess"}
	if stranger.call(test.Context(), http.MethodPost, stopPath) == nil {
		test.Error("a wrong secret must be refused")
	}
	if err := started.request.call(test.Context(), http.MethodGet, pingPath); err != nil {
		test.Errorf("the host must keep running, got %v", err)
	}
}

func TestFailedLaunchLeavesNothingBehind(test *testing.T) {
	test.Parallel()
	dataDir, refused := test.TempDir(), errors.New("refused")
	if _, err := StartCore(test.Context(), dataDir, 1, func(context.Context) error { return refused }); !errors.Is(err, refused) {
		test.Errorf("unexpected error %v", err)
	}
	// 启动得慢的宿主读不到参数，就不会在没人管理的情况下运行
	if err := RunHost(os.Args[0], dataDir, slog.New(slog.DiscardHandler)); !errors.Is(err, fs.ErrNotExist) {
		test.Errorf("a late host must give up, got %v", err)
	}
	if hasStopped, err := StopLeftover(dataDir); err != nil || hasStopped {
		test.Errorf("nothing was started, got %t, %v", hasStopped, err)
	}
}

// 主程序可能在宿主启动的任何时刻退出，都不能留下没人能结束的内核。
func TestCoreAbandonedWhileStartingDoesNotKeepRunning(test *testing.T) {
	test.Parallel()
	for delay := time.Duration(0); delay <= 200*time.Millisecond; delay += 10 * time.Millisecond {
		test.Run(delay.String(), func(test *testing.T) {
			test.Parallel()
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				test.Fatal(err)
			}
			port := listener.Addr().(*net.TCPAddr).Port
			listener.Close()
			dataDir := test.TempDir()
			host := exec.Command(os.Args[0], simulatedHostRole, dataDir)
			ctx, cancel := context.WithTimeout(test.Context(), delay)
			defer cancel()
			core, err := StartCore(ctx, dataDir, port, func(context.Context) error { return host.Start() })
			if err == nil {
				core.Stop(0)
			}
			exited := make(chan struct{})
			go func() { _ = host.Wait(); close(exited) }()
			select {
			case <-exited:
			case <-time.After(eventTimeout):
				_ = host.Process.Kill()
				test.Error("the host keeps running although nobody can stop it")
			}
		})
	}
}

func TestDamagedRequestDoesNotPreventStartup(test *testing.T) {
	test.Parallel()
	dataDir := test.TempDir()
	if err := os.WriteFile(requestPath(dataDir), []byte("{"+strconv.Itoa(1)), 0o600); err != nil {
		test.Fatal(err)
	}
	if hasStopped, err := StopLeftover(dataDir); err != nil || hasStopped {
		test.Errorf("unexpected result %t, %v", hasStopped, err)
	}
}
