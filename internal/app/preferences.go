package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

const (
	// 第一次打开国内直连时要下载 IP 数据库，所以比平时长
	rehearsalTimeout = ipDatabaseTimeout + 2*configCheckTimeout
	portRetryDelay   = 2 * time.Second
	// 浏览器收到操作成功的应答之后才能关闭页面服务
	answerGrace = time.Second
)

var errRestartRequested = errors.New("restarting to use the new settings")

// RunWithRestarts 一直运行到 ctx 被取消。用户在页面上保存或导入设置之后，用新的设置重新开始；新的设置启动不了时换回原来的。
func RunWithRestarts(ctx context.Context, configured *settings.Settings, create func(configured *settings.Settings) *Dispatcher) error {
	// former 是换用新的设置之前的配置文件，undo 恢复那时的各个文件
	former := configured
	var undo func() error
	var failure error
	for {
		dispatcher := create(configured)
		if failure != nil {
			dispatcher.preferences.failure = failure
		}
		err := dispatcher.Run(ctx)
		if errors.Is(err, errRestartRequested) {
			former, undo, failure = configured, dispatcher.restart.undo, nil
			if next := dispatcher.restart.configured; next != nil {
				configured = next
			}
			continue
		}
		// 已经正常运行过，说明问题不在设置
		if err == nil || undo == nil || dispatcher.isReady() || ctx.Err() != nil {
			return err
		}
		failure = fmt.Errorf("the new settings do not work, the former ones are used again: %w", err)
		dispatcher.logger.Error("cannot start with the new settings, using the former ones again", "error", err)
		if err := undo(); err != nil {
			return errors.Join(failure, err)
		}
		configured, undo = former, nil
	}
}

func (dispatcher *Dispatcher) Preferences() (status.Preferences, error) {
	configured := dispatcher.preferences.configured
	described := status.Preferences{Values: dispatcher.settings.Preferences(), Configured: configured.Preferences(), HasFile: configured.ConfigPath != ""}
	if failure := dispatcher.preferences.failure; failure != nil {
		described.Failure = failure.Error()
	}
	adapters, err := platform.ConnectedAdapters()
	if err != nil && !errors.Is(err, errors.ErrUnsupported) {
		return described, err
	}
	described.Adapters = append([]string{}, adapters...)
	return described, nil
}

// ResetPreferences 恢复配置文件里的设置。
func (dispatcher *Dispatcher) ResetPreferences(ctx context.Context) error {
	return dispatcher.SavePreferences(ctx, dispatcher.preferences.configured.Preferences())
}

// SavePreferences 确认新的设置可以使用之后保存并重新开始，现有的连接会断开。启动完成之前也能使用，否则端口冲突时没有地方可以改。
func (dispatcher *Dispatcher) SavePreferences(ctx context.Context, values settings.Preferences) error {
	if !dispatcher.coreChange.TryLock() {
		return status.ErrNotReady
	}
	// 重新开始之后不再使用这个对象，成功时不解锁，这样收尾期间不会再接受别的改动
	isRestarting := false
	defer func() {
		if !isRestarting {
			dispatcher.coreChange.Unlock()
		}
	}()
	sources, err := loadSources(dispatcher.sourcesPath(), dispatcher.preferences.configured.Sources)
	if err != nil {
		return err
	}
	// 端口也不能和页面上添加的来源冲突
	complete := *dispatcher.preferences.configured
	complete.Sources = sources.list()
	next, err := complete.WithPreferences(values)
	if err != nil {
		return err
	}
	if err := dispatcher.checkPorts(next); err != nil {
		return err
	}
	// 用户可能已经关掉页面，仍然要完成
	if err := dispatcher.rehearse(context.WithoutCancel(ctx), next); err != nil {
		return err
	}
	former := dispatcher.settings.Preferences()
	if err := dispatcher.preferences.save(values); err != nil {
		return err
	}
	isRestarting = true
	dispatcher.restart = restartPlan{undo: func() error { return dispatcher.preferences.save(former) }}
	dispatcher.logger.Info("restarting to use the settings saved on the page")
	dispatcher.stop(errRestartRequested)
	return nil
}

func (dispatcher *Dispatcher) checkPorts(next *settings.Settings) error {
	// 本程序自己正在使用的端口重新开始时会让出来，所以两个端口可以互换
	ours := []int{dispatcher.pagePort}
	if dispatcher.listenConflict.Load() == nil {
		ours = append(ours, dispatcher.settings.ListenPort)
	}
	if !slices.Contains(ours, next.ListenPort) && (isAnswering(next.ListenPort) || ensurePortIsFree(next.ListenPort) != nil) {
		return settings.ProblemListenPortTaken
	}
	if !slices.Contains(ours, next.WebPort) && (isAnswering(next.WebPort) || ensureTCPIsFree(next.WebPort) != nil) {
		return settings.ProblemWebPortTaken
	}
	return nil
}

// rehearse 用新的设置生成配置并让 mihomo 校验，这样有问题时正在使用的代理不受影响。
func (dispatcher *Dispatcher) rehearse(ctx context.Context, next *settings.Settings) error {
	ctx, cancel := context.WithTimeout(ctx, rehearsalTimeout)
	defer cancel()
	candidate := newDispatcher(next, slog.New(slog.DiscardHandler))
	candidate.ipDatabase, candidate.domainDatabase = dispatcher.ipDatabase, dispatcher.domainDatabase
	if err := candidate.Check(ctx); err != nil {
		return fmt.Errorf("the new settings do not work: %w", err)
	}
	if next.ChinaDirect && !dispatcher.settings.ChinaDirect && !dispatcher.ipDatabase.Exists(next.DataDir) {
		return settings.ProblemGeoDatabaseMissing
	}
	return nil
}

// waitForListenPort 在代理端口被占用时一直等到它空出来。页面打不开时直接返回错误，因为没有别的地方可以说明原因。
func (dispatcher *Dispatcher) waitForListenPort(ctx context.Context) error {
	port := dispatcher.settings.ListenPort
	for {
		err := ensurePortIsFree(port)
		if err == nil {
			dispatcher.listenConflict.Store(nil)
			return nil
		}
		if dispatcher.pagePort == 0 {
			return err
		}
		if dispatcher.listenConflict.Load() == nil {
			dispatcher.logger.Error("waiting for the port, close the other program or choose another port on the settings page", "error", err)
			// 上次异常退出时系统代理可能还指向这个端口，不能把流量交给占用它的程序
			if _, err := dispatcher.systemProxy.Pause(); err != nil {
				dispatcher.logger.Error("the system proxy was not restored", "error", err)
			}
		}
		dispatcher.listenConflict.Store(describeConflict(port))
		if err := sleep(ctx, portRetryDelay); err != nil {
			return err
		}
	}
}

func describeConflict(port int) *status.PortConflict {
	conflict := &status.PortConflict{Port: port}
	if programs, err := platform.ListeningProcessNames(port); err == nil && len(programs) > 0 {
		conflict.Program = programs[0]
	}
	return conflict
}
