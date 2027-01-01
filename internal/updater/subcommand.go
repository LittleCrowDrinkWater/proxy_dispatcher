package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/web"
)

// Subcommand 让本程序作为更新进程运行，由 Handover.Launch 使用。
const Subcommand = "finish_update"

const pollInterval = 250 * time.Millisecond

// RunSubcommand 完成更新，path 是 Launch 写好的文件。
func RunSubcommand(path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var handover Handover
	if err := json.Unmarshal(content, &handover); err != nil {
		return fmt.Errorf("read the handover: %w", err)
	}
	log, err := os.Create(filepath.Join(handover.DataDir, "logs", "update.log"))
	if err != nil {
		return fmt.Errorf("open the log: %w", err)
	}
	defer log.Close()
	return handover.finish(context.Background(), slog.New(slog.NewTextHandler(log, nil)), usualPatience)
}

// finish 换上新版本并启动。没有成功时换回原来的，启动它，并留下原因。
func (handover *Handover) finish(ctx context.Context, logger *slog.Logger, limits patience) error {
	logger.Info("updating", "from", handover.Former, "to", handover.Version)
	if !platform.WaitForExit(handover.ProcessID, limits.exit) {
		err := errors.New("the former program did not exit")
		logger.Error("nothing was changed", "reason", err)
		return errors.Join(err, Result{Version: handover.Version, Reason: err.Error()}.save(handover.DataDir))
	}
	files := &replacement{files: handover.Files, next: handover.workPath("next"), previous: handover.workPath("previous"), target: handover.ProgramDir}
	err := files.apply()
	if err == nil {
		err = handover.start(ctx, handover.Version, limits)
	}
	if err == nil {
		logger.Info("the new version is running")
		return errors.Join(os.RemoveAll(files.next), os.RemoveAll(files.previous))
	}
	logger.Error("going back to the former version", "reason", err)
	failure := errors.Join(err, Result{Version: handover.Version, Reason: err.Error()}.save(handover.DataDir), files.undo())
	if err := handover.start(ctx, handover.Former, limits); err != nil {
		logger.Error("the former version did not start either", "reason", err)
		return errors.Join(failure, err)
	}
	return failure
}

// start 启动程序文件夹里的程序，等到页面上出现指定的版本。没有等到时结束它，这样文件才能再次替换。
func (handover *Handover) start(ctx context.Context, version string, limits patience) error {
	command := exec.Command(handover.programPath(programFile), append([]string{"run"}, handover.settingsArguments()...)...)
	command.Dir = handover.ProgramDir
	command.SysProcAttr = platform.BackgroundProcess()
	if err := command.Start(); err != nil {
		return fmt.Errorf("start %s: %w", version, err)
	}
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	ctx, cancel := context.WithTimeout(ctx, limits.start)
	defer cancel()
	var openedAt time.Time
	for {
		address, snapshot, isRunning := web.FindRunning(ctx, handover.DataDir)
		if isRunning && snapshot.Version == version {
			if openedAt.IsZero() {
				openedAt = time.Now()
			}
			if snapshot.Phase != status.PhaseStarting || time.Since(openedAt) > limits.steady {
				return nil
			}
		}
		select {
		case err := <-exited:
			return fmt.Errorf("%s ended at once, the reason is in %s: %v", version, filepath.Join(handover.DataDir, "logs", "dispatcher.log"), err)
		case <-ctx.Done():
			var remaining time.Duration
			if requestExit(address) {
				remaining = limits.exit
			}
			select {
			case <-exited:
			case <-time.After(remaining):
				_ = command.Process.Kill()
				<-exited
			}
			return fmt.Errorf("the page of %s did not open", version)
		case <-time.After(pollInterval):
		}
	}
}

// requestExit 让程序自己退出，这样它会恢复系统代理。页面打不开时返回假，只能强行结束它。
func requestExit(address string) bool {
	if address == "" {
		return false
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	response, err := client.Post(address+"/api/exit", "application/json", nil)
	if err != nil {
		return false
	}
	return response.Body.Close() == nil
}
