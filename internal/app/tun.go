package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.yaml.in/yaml/v3"

	"proxy_dispatcher/internal/elevation"
	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
)

const (
	tunReadyTimeout  = 10 * time.Second
	tunSwitchTimeout = 90 * time.Second
	// Ninja 重新打开节点端口时会短暂关闭自己的 TUN，马上接管会和它冲突
	tunResumeDelay = time.Minute
	// 提权的内核连续启动失败这么多次后，改用普通方式运行，至少保证代理端口可用
	tunRecoveryAttempts = 3
)

var errTunNeedsPermission = errors.New("administrator rights are needed again, turn on the tun once more")

// SetTun 打开或关闭 TUN。两种情况都要重新启动内核，现有的连接会断开。
func (dispatcher *Dispatcher) SetTun(ctx context.Context, isOn bool) error {
	if !dispatcher.host.IsSupported() {
		return status.ErrTunUnsupported
	}
	if !dispatcher.isReady() {
		return status.ErrNotReady
	}
	// 等待授权时再次点击不能弹出第二个授权窗口
	if !dispatcher.coreChange.TryLock() {
		return status.ErrNotReady
	}
	defer dispatcher.coreChange.Unlock()
	// 用户授权时可能已经关掉页面，仍然要完成切换
	ctx = context.WithoutCancel(ctx)
	if isOn && !dispatcher.tun.isOn() {
		if _, err := dispatcher.planTun(); err != nil {
			return err
		}
		// 等用户授权可能要很久，不能占用主循环
		if err := dispatcher.host.Ensure(ctx); err != nil {
			return err
		}
	}
	return dispatcher.executeWithin(ctx, tunSwitchTimeout, func(ctx context.Context) error { return dispatcher.switchTun(ctx, isOn) })
}

func (dispatcher *Dispatcher) switchTun(ctx context.Context, isOn bool) error {
	if isOn == dispatcher.tun.isOn() {
		return dispatcher.tun.want(isOn)
	}
	var plan *mihomo.TunInput
	if isOn {
		// 等待授权期间情况可能有变化，所以重新检查
		var err error
		if plan, err = dispatcher.planTun(); err != nil {
			return err
		}
	}
	dispatcher.coreInput.Tun = plan
	dispatcher.tun.setActive(isOn)
	dispatcher.process.Stop(stopGrace)
	if err := dispatcher.replaceCore(ctx); err != nil {
		return err
	}
	if state, problem := dispatcher.tun.state(); state == status.TunFailed {
		return errors.New(problem)
	}
	dispatcher.logger.Info("tun switched", "is_on", isOn)
	return dispatcher.tun.want(isOn)
}

func (dispatcher *Dispatcher) replaceCore(ctx context.Context) error {
	if err := dispatcher.writeConfig(); err != nil {
		return err
	}
	if err := dispatcher.startCoreOrFallBack(ctx); err != nil {
		return err
	}
	if err := dispatcher.loadNodes(ctx); err != nil {
		return err
	}
	dispatcher.monitor.CheckEverything()
	return dispatcher.monitor.Reapply(ctx)
}

// planTun 返回打开 TUN 需要的设置，现在不能打开时返回原因。
func (dispatcher *Dispatcher) planTun() (*mihomo.TunInput, error) {
	if other := dispatcher.otherTunAdapter(); other != "" {
		return nil, fmt.Errorf("%w: %s", status.ErrTunConflict, other)
	}
	plan := &mihomo.TunInput{PhysicalAdapter: dispatcher.settings.InterfaceName, StrictRoute: dispatcher.settings.Tun.StrictRoute}
	if plan.PhysicalAdapter == "" {
		adapter, err := dispatcher.findAdapter()
		if err != nil {
			return nil, fmt.Errorf("the network is not connected: %w", err)
		}
		plan.PhysicalAdapter = adapter.Name
	}
	return plan, nil
}

// otherTunAdapter 返回其他程序正开着的虚拟网卡，没有时返回空字符串。
func (dispatcher *Dispatcher) otherTunAdapter() string {
	for _, configured := range dispatcher.settings.Sources {
		if configured.TunAdapter != "" && platform.AdapterIsUp(configured.TunAdapter) {
			return configured.TunAdapter
		}
	}
	adapter, err := dispatcher.findAdapter()
	if err == nil && adapter.IsVirtual && adapter.Name != mihomo.TunAdapterName {
		return adapter.Name
	}
	return ""
}

// openTunAtStart 在第一次启动内核之前调用，沿用上次的开关状态。
func (dispatcher *Dispatcher) openTunAtStart() {
	if state, _ := dispatcher.tun.state(); state != status.TunWaiting {
		return
	}
	if !dispatcher.host.IsUsable() {
		dispatcher.tun.fail(errTunNeedsPermission)
		dispatcher.logger.Warn("the tun stays off", "reason", errTunNeedsPermission)
		return
	}
	plan, err := dispatcher.planTun()
	if err != nil {
		dispatcher.logger.Warn("the tun stays off for now, it will be turned on when possible", "reason", err)
		return
	}
	dispatcher.coreInput.Tun = plan
	dispatcher.tun.setActive(true)
}

// resumeTun 在障碍消失后打开用户要求的 TUN，例如其他程序的 TUN 已经关闭，或者已经连上网络。
func (dispatcher *Dispatcher) resumeTun(ctx context.Context) {
	if state, _ := dispatcher.tun.state(); state != status.TunWaiting {
		return
	}
	_, err := dispatcher.planTun()
	if !dispatcher.tun.hasBeenClear(err == nil, dispatcher.tunResumeDelay) {
		return
	}
	if err := dispatcher.switchTun(ctx, true); err != nil && ctx.Err() == nil {
		dispatcher.logger.Error("cannot turn on the tun", "error", err)
	}
}

// startCoreOrFallBack 在开启 TUN 的内核无法启动时，改用普通方式启动。
func (dispatcher *Dispatcher) startCoreOrFallBack(ctx context.Context) error {
	err := dispatcher.startCore(ctx)
	if err == nil || ctx.Err() != nil || !dispatcher.tun.isOn() {
		return err
	}
	if err := dispatcher.giveUpTun(err); err != nil {
		return err
	}
	return dispatcher.startCore(ctx)
}

func (dispatcher *Dispatcher) giveUpTun(reason error) error {
	dispatcher.logger.Error("cannot turn on the tun, continuing without it", "error", reason)
	dispatcher.tun.fail(reason)
	dispatcher.coreInput.Tun = nil
	return dispatcher.writeConfig()
}

func (dispatcher *Dispatcher) launchCore(ctx context.Context) (coreProcess, error) {
	if err := archiveCoreLog(dispatcher.options.LogPath, filepath.Join(dispatcher.settings.DataDir, LogDirectory)); err != nil {
		dispatcher.logger.Warn("the previous core log was not kept", "error", err)
	}
	if !dispatcher.tun.isOn() {
		process, err := mihomo.StartProcess(dispatcher.options)
		if err != nil {
			return nil, err
		}
		return process, nil
	}
	ports, err := allocatePorts(1)
	if err != nil {
		return nil, err
	}
	core, err := elevation.StartCore(ctx, dispatcher.settings.DataDir, ports[0], dispatcher.host.Launch)
	if err != nil {
		return nil, err
	}
	return core, nil
}

// waitForTun 确认虚拟网卡已经启用，因为 mihomo 创建失败时只写日志，不会退出。
func (dispatcher *Dispatcher) waitForTun(ctx context.Context) error {
	if !dispatcher.tun.isOn() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, tunReadyTimeout)
	defer cancel()
	for !dispatcher.isTunUp() {
		if err := sleep(ctx, pollInterval); err != nil {
			return fmt.Errorf("the tun adapter was not created, see %s: %w", dispatcher.options.LogPath, err)
		}
	}
	return nil
}

func (dispatcher *Dispatcher) writeConfig() error {
	_, err := dispatcher.renderConfig()
	return err
}

// reloadCore 让正在运行的 mihomo 换用新的配置，不重新启动。
func (dispatcher *Dispatcher) reloadCore(ctx context.Context) error {
	content, err := dispatcher.renderConfig()
	if err != nil {
		return err
	}
	if err := dispatcher.controller.ReloadConfig(ctx, content); err != nil {
		return fmt.Errorf("reload core config: %w", err)
	}
	return nil
}

// renderConfig 写好 mihomo 需要的全部文件，返回配置的内容。
func (dispatcher *Dispatcher) renderConfig() ([]byte, error) {
	if err := dispatcher.pageRules.writeAll(); err != nil {
		return nil, err
	}
	content, err := yaml.Marshal(mihomo.BuildConfig(dispatcher.coreInput))
	if err != nil {
		return nil, fmt.Errorf("encode core config: %w", err)
	}
	if err := os.WriteFile(dispatcher.options.ConfigPath, content, 0o600); err != nil {
		return nil, fmt.Errorf("write core config: %w", err)
	}
	dispatcher.publishedDNSRoute.Store(new(dnsRouteOf(dispatcher.coreInput)))
	return content, nil
}

func (dispatcher *Dispatcher) describeTun() status.Tun {
	if !dispatcher.host.IsSupported() {
		return status.Tun{State: status.TunUnavailable}
	}
	state, problem := dispatcher.tun.state()
	return status.Tun{State: state, Problem: problem, OtherAdapter: dispatcher.otherTunAdapter()}
}
