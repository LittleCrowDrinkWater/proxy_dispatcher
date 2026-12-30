package mihomo

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"proxy_dispatcher/internal/platform"
)

func TestStopLeftoverAcceptsAProcessThatHasExited(test *testing.T) {
	// command 一直持有句柄，进程退出后系统仍保留它的进程对象
	command := exec.Command(os.Args[0], "-test.run=^$")
	if err := command.Start(); err != nil {
		test.Fatal(err)
	}
	defer func() { _ = command.Wait() }()
	recordPath := filepath.Join(test.TempDir(), "core_process.json")
	if err := saveProcessRecord(recordPath, command.Process.Pid); err != nil {
		test.Fatal(err)
	}
	if !platform.WaitForExit(command.Process.Pid, 10*time.Second) {
		test.Fatal("the process did not exit")
	}
	if stopped, err := StopLeftover(recordPath); stopped || err != nil {
		test.Fatalf("expected nothing to stop, got %v, error %v", stopped, err)
	}
	if _, err := os.Stat(recordPath); !errors.Is(err, fs.ErrNotExist) {
		test.Errorf("the outdated record was kept: %v", err)
	}
}
