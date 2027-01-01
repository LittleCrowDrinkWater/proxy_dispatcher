package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"time"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/updater"
	"proxy_dispatcher/internal/version"
)

const (
	// updateLeftoverDelay 之后，负责上一次更新的进程已经结束，可以删除它留下的文件
	updateLeftoverDelay = 3 * time.Minute
	coreChangeInterval  = 200 * time.Millisecond
)

// newInstallation 描述正在运行的程序。找不到程序的位置时当作自行编译的版本，不能更新。
func newInstallation(configured *settings.Settings) updater.Installation {
	executable, err := os.Executable()
	installation := updater.Installation{Executable: executable, Version: version.Current(), DataDir: configured.DataDir, ConfigPath: configured.ConfigPath}
	if err != nil {
		installation.Version = ""
	}
	return installation
}

// LatestRelease 查询 GitHub 上最新的版本。只在用户要求时才访问。
func (dispatcher *Dispatcher) LatestRelease(ctx context.Context) (status.Release, error) {
	latest, err := dispatcher.updateOrigin.Latest(ctx, dispatcher.updateClients())
	if err != nil {
		return status.Release{}, err
	}
	return status.Release{Version: latest, IsNewer: updater.IsNewer(latest, dispatcher.installation.Version), Address: dispatcher.updateOrigin.PageOf(latest)}, nil
}

// StartUpdate 在后台下载并换上新的版本，进度在 Program 里。
func (dispatcher *Dispatcher) StartUpdate(version string) error {
	if !updater.IsRelease(dispatcher.installation.Version) {
		return status.UpdateProblemSelfBuilt
	}
	if !updater.IsNewer(version, dispatcher.installation.Version) {
		return status.UpdateProblemNotNewer
	}
	if !dispatcher.updates.begin(version) {
		return status.ErrNotReady
	}
	return nil
}

// performUpdates 一直运行到 ctx 被取消，重新启动代理时会中断还没有完成的下载。
func (dispatcher *Dispatcher) performUpdates(ctx context.Context) {
	leftover := time.After(updateLeftoverDelay)
	for {
		select {
		case <-ctx.Done():
			return
		case <-leftover:
			if err := dispatcher.installation.CleanUp(); err != nil {
				dispatcher.logger.Warn("the files of the last update were not removed", "error", err)
			}
		case version := <-dispatcher.updates.requests:
			leftover = nil
			if err := dispatcher.update(ctx, version); err != nil && ctx.Err() == nil {
				dispatcher.logger.Warn("the program was not updated", "version", version, "error", err)
				dispatcher.updates.fail(err)
			}
		}
	}
}

func (dispatcher *Dispatcher) update(ctx context.Context, version string) error {
	dispatcher.logger.Info("downloading a new version", "version", version)
	if err := updater.ForgetResult(dispatcher.settings.DataDir); err != nil {
		return err
	}
	handover, err := dispatcher.installation.Prepare(ctx, dispatcher.updateOrigin, dispatcher.updateClients(), version, dispatcher.updates.report)
	if err != nil {
		return err
	}
	// 其他改动完成之后才能退出，之后也不再接受新的改动
	if err := dispatcher.waitForCoreChange(ctx); err != nil {
		return err
	}
	if err := handover.Launch(dispatcher.installation.Executable); err != nil {
		dispatcher.coreChange.Unlock()
		return err
	}
	dispatcher.updates.enter(status.UpdateReplacing)
	dispatcher.logger.Info("exiting, the new version takes over", "version", version)
	dispatcher.stop(errExitRequested)
	return nil
}

func (dispatcher *Dispatcher) waitForCoreChange(ctx context.Context) error {
	for !dispatcher.coreChange.TryLock() {
		if err := sleep(ctx, coreChangeInterval); err != nil {
			return err
		}
	}
	return nil
}

// describeUpdate 在没有进行更新时，说明上一次更新为什么没有成功。换文件时的失败由更新进程记录。
func (dispatcher *Dispatcher) describeUpdate() status.Update {
	state := dispatcher.updates.current()
	if state.Stage != status.UpdateIdle || state.Problem != "" {
		return state
	}
	if result := updater.ReadResult(dispatcher.settings.DataDir); updater.IsNewer(result.Version, dispatcher.installation.Version) {
		return status.Update{Stage: status.UpdateIdle, Version: result.Version, Problem: status.UpdateProblemReplacement, Reason: result.Reason}
	}
	return state
}

// updateClients 先经过代理访问 GitHub，代理不可用时直连。
func (dispatcher *Dispatcher) updateClients() []*http.Client {
	proxied := http.ProxyURL(&url.URL{Scheme: "http", Host: localAddress(dispatcher.settings.ListenPort)})
	var clients []*http.Client
	for _, proxy := range []func(*http.Request) (*url.URL, error){proxied, nil} {
		clients = append(clients, &http.Client{Transport: &http.Transport{Proxy: proxy, DisableKeepAlives: true}, CheckRedirect: refuseDowngrade})
	}
	return clients
}

// refuseDowngrade 不跟随从加密网址到不加密网址的跳转，否则下载的内容和校验值可能一起被换掉。
func refuseDowngrade(request *http.Request, previous []*http.Request) error {
	if previous[0].URL.Scheme == "https" && request.URL.Scheme != "https" {
		return errors.New("refused an unencrypted redirect")
	}
	if len(previous) >= 10 {
		return errors.New("too many redirects")
	}
	return nil
}
