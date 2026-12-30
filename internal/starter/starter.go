// Package starter 在后台启动主程序，供双击和开机启动使用。
package starter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/web"
)

const (
	// Subcommand 和 QuietFlag 会写进开机启动的登记，改名会让已有的登记失效
	Subcommand = "start"
	QuietFlag  = "-quiet"

	startTimeout = 30 * time.Second
	// 连续双击两次时，后启动的那份会退出，这时等先启动的打开页面
	concurrentGrace = 5 * time.Second
	pollInterval    = 100 * time.Millisecond
)

// Starter 启动主程序，并在页面能打开之后交给 Open。
type Starter struct {
	// Arguments 是主程序的参数
	Arguments []string
	DataDir   string
	Open      func(address string) error
}

// Start 在主程序已经运行时只打开页面，否则启动它并等页面打开。启动失败时返回它给出的原因。
func (starter Starter) Start(ctx context.Context) error {
	if address, isRunning := web.FindPage(ctx, starter.DataDir); isRunning {
		return starter.Open(address)
	}
	var reason bytes.Buffer
	command, err := starter.launch(&reason)
	if err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	for {
		if address, isRunning := web.FindPage(ctx, starter.DataDir); isRunning {
			return starter.Open(address)
		}
		select {
		case err := <-exited:
			if address, isRunning := starter.waitForOther(ctx); isRunning {
				return starter.Open(address)
			}
			return describeExit(err, reason.String())
		case <-ctx.Done():
			return fmt.Errorf("the page did not open, the reason is in %s", filepath.Join(starter.DataDir, "logs"))
		case <-time.After(pollInterval):
		}
	}
}

// StartQuietly 启动主程序后马上返回。已经在运行时，新启动的那份会自己退出。
func (starter Starter) StartQuietly() error {
	command, err := starter.launch(nil)
	if err != nil {
		return err
	}
	return command.Process.Release()
}

func (starter Starter) launch(reason *bytes.Buffer) (*exec.Cmd, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("locate this program: %w", err)
	}
	command := exec.Command(executable, starter.Arguments...)
	command.Dir = filepath.Dir(executable)
	command.SysProcAttr = platform.BackgroundProcess()
	if reason != nil {
		command.Stderr = reason
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("start in the background: %w", err)
	}
	return command, nil
}

func (starter Starter) waitForOther(ctx context.Context) (string, bool) {
	for deadline := time.Now().Add(concurrentGrace); time.Now().Before(deadline) && ctx.Err() == nil; time.Sleep(pollInterval) {
		if address, isRunning := web.FindPage(ctx, starter.DataDir); isRunning {
			return address, true
		}
	}
	return "", false
}

func describeExit(err error, reason string) error {
	if reason = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(reason), "error:")); reason != "" {
		return errors.New(reason)
	}
	return fmt.Errorf("the program ended unexpectedly: %v", err)
}
