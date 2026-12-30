//go:build !windows

package platform

import (
	"errors"
	"os"
	"syscall"
	"time"
)

func SeparateProcessGroup() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

func BackgroundProcess() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

func IsExecutableRunning(string) (bool, error) {
	return false, errors.ErrUnsupported
}

func RequestExit(process *os.Process) error {
	return process.Signal(syscall.SIGTERM)
}

func ProcessCreationTime(int) (int64, error) {
	return 0, errors.ErrUnsupported
}

func WaitForExit(int, time.Duration) bool {
	return false
}
