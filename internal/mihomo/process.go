package mihomo

import (
	"fmt"
	"os"
	"os/exec"
	"time"

	"proxy_dispatcher/internal/platform"
)

type Process struct {
	command    *exec.Cmd
	recordPath string
	done       chan struct{}
	exitError  error
}

func StartProcess(options ProcessOptions) (*Process, error) {
	logFile, err := os.OpenFile(options.LogPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open core log: %w", err)
	}
	command := exec.Command(options.CorePath, "-d", options.DataDir, "-f", options.ConfigPath)
	command.Stdout = logFile
	command.Stderr = logFile
	command.SysProcAttr = platform.SeparateProcessGroup()
	if options.IsHidden {
		command.SysProcAttr = platform.BackgroundProcess()
	}
	if err := command.Start(); err != nil {
		logFile.Close()
		return nil, fmt.Errorf("start core: %w", err)
	}
	process := &Process{command: command, recordPath: options.RecordPath, done: make(chan struct{})}
	go func() {
		process.exitError = command.Wait()
		logFile.Close()
		close(process.done)
	}()
	if err := saveProcessRecord(options.RecordPath, command.Process.Pid); err != nil {
		process.Stop(0)
		return nil, fmt.Errorf("save process record: %w", err)
	}
	return process, nil
}

func (process *Process) Done() <-chan struct{} {
	return process.done
}

// ExitError 只有在 Done 关闭之后才有意义。
func (process *Process) ExitError() error {
	return process.exitError
}

// Stop 先请求 mihomo 自行退出，超过 grace 仍未退出时强制结束。
func (process *Process) Stop(grace time.Duration) {
	defer os.Remove(process.recordPath)
	select {
	case <-process.done:
		// 进程号可能已被系统分配给别的程序，不能再向它发送任何信号
		return
	default:
	}
	if grace > 0 && platform.RequestExit(process.command.Process) == nil {
		select {
		case <-process.done:
		case <-time.After(grace):
		}
	}
	_ = process.command.Process.Kill()
	<-process.done
}
