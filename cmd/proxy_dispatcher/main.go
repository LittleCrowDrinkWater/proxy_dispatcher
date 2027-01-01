package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"

	"proxy_dispatcher/internal/activity"
	"proxy_dispatcher/internal/app"
	"proxy_dispatcher/internal/browserpolicy"
	"proxy_dispatcher/internal/elevation"
	"proxy_dispatcher/internal/launcher"
	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/starter"
	"proxy_dispatcher/internal/updater"
	"proxy_dispatcher/internal/version"
)

// logFileLimit 是程序日志的上限，写满后换新文件。平时每天几十 KB，两份够看一个多月。
const logFileLimit = 2 << 20

const noConfigFlag = "-no_config"

const usage = `usage: proxy_dispatcher [start] [-config config.yaml] [-quiet]
       proxy_dispatcher <run|check> [-config config.yaml | -no_config]
       proxy_dispatcher <version|uninstall_tun>`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := execute(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func execute(ctx context.Context, arguments []string) error {
	if len(arguments) > 1 && arguments[0] == launcher.Subcommand {
		return launcher.RunSubcommand(arguments[1:])
	}
	if elevation.IsSubcommand(arguments) {
		return elevation.RunSubcommand(arguments)
	}
	if browserpolicy.IsSubcommand(arguments) {
		return browserpolicy.RunSubcommand(arguments)
	}
	if len(arguments) == 2 && arguments[0] == updater.Subcommand {
		return updater.RunSubcommand(arguments[1])
	}
	if len(arguments) == 0 {
		return start(ctx, nil)
	}
	switch arguments[0] {
	case starter.Subcommand:
		return start(ctx, arguments[1:])
	case "version":
		fmt.Println(version.Current())
		return nil
	case "run", "check":
	default:
		return errors.New(usage)
	}
	loaded, err := loadSettings(arguments[0], arguments[1:])
	if err != nil {
		return err
	}
	if arguments[0] == "run" {
		logger := newLogger(loaded.DataDir)
		err := run(ctx, loaded, logger)
		if err != nil {
			logger.Error("stopped", "reason", err)
		}
		return err
	}
	if err := app.NewDispatcher(loaded, slog.New(slog.NewTextHandler(os.Stdout, nil))).Check(ctx); err != nil {
		return err
	}
	fmt.Println("settings are valid")
	return nil
}

func loadSettings(subcommand string, arguments []string) (*settings.Settings, error) {
	flags := flag.NewFlagSet(subcommand, flag.ContinueOnError)
	configPath := flags.String("config", "config.yaml", "path of the settings file")
	hasNoConfig := flags.Bool(strings.TrimPrefix(noConfigFlag, "-"), false, "use the built-in settings and keep the data next to the program")
	if err := flags.Parse(arguments); err != nil {
		return nil, err
	}
	if *hasNoConfig {
		return settings.Default()
	}
	return settings.Load(*configPath)
}

// newLogger 把日志同时写到控制台和数据目录，后台运行时没有人能看到控制台。
func newLogger(dataDir string) *slog.Logger {
	directory := filepath.Join(dataDir, app.LogDirectory)
	file, err := activity.OpenLogFile(filepath.Join(directory, "dispatcher.log"), logFileLimit)
	if err != nil {
		logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
		logger.Warn("logs are only written to the console", "error", err)
		return logger
	}
	// 程序崩溃时的信息由运行时直接写出，不经过上面的日志
	if crash, err := os.OpenFile(filepath.Join(directory, "crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		_ = debug.SetCrashOutput(crash, debug.CrashOptions{})
		crash.Close()
	}
	return slog.New(slog.NewTextHandler(io.MultiWriter(file, os.Stdout), nil))
}

// run 在注销、关机和其他程序请求退出时也等收尾完成，否则重新开机后系统代理仍指向没有运行的程序，浏览器打不开网页。
//
// 本程序最先收尾退出，关机较慢时可能又被启动工具拉起来。这时再启动其他客户端，它会被强行结束，来不及恢复系统 DNS。
func run(ctx context.Context, loaded *settings.Settings, logger *slog.Logger) error {
	if platform.IsSessionEnding() {
		return app.ErrSessionEnding
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	finished := make(chan struct{})
	defer close(finished)
	err := platform.WatchExitRequests(func(isSessionEnding bool) {
		if isSessionEnding {
			cancel(app.ErrSessionEnding)
		} else {
			cancel(nil)
		}
		<-finished
	})
	if err != nil {
		logger.Warn("cannot watch for exit requests, turn off the system proxy before shutting down", "error", err)
	}
	return app.RunWithRestarts(ctx, loaded, func(configured *settings.Settings) *app.Dispatcher { return app.NewDispatcher(configured, logger) })
}
