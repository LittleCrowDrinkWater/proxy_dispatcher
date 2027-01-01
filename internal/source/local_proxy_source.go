package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"go.yaml.in/yaml/v3"

	"proxy_dispatcher/internal/client"
	"proxy_dispatcher/internal/launcher"
	"proxy_dispatcher/internal/settings"
)

const (
	// wholeClientName 是读不到节点列表时，代表整个客户端的出口名称
	wholeClientName = "whole_client"

	clientReadyTimeout = 45 * time.Second
	reachablePollDelay = 300 * time.Millisecond
)

// LocalProxySource 把其他代理客户端的本地端口登记为一个出口；
// 客户端能按节点开放端口时，改为每个节点登记一个出口。
type LocalProxySource struct {
	configured      settings.SourceSettings
	dataDir         string
	directIsBound   bool
	client          client.Client
	written         []byte
	listProcesses   func(port int) ([]string, error)
	adapterIsActive func(name string) bool
	logger          *slog.Logger
	// launcher 为空表示客户端不由本程序启动
	launcher clientLauncher
	// isStarting 表示中途退出的客户端刚被重新启动，还没有准备好
	isStarting atomic.Bool
}

type clientLauncher interface {
	Ensure() (launcher.State, error)
	Revive() (launcher.State, error)
}

func (local *LocalProxySource) Name() string {
	return local.configured.Name
}

// Prepare 不因客户端暂时没有运行而失败，它可能稍后才启动，这类情况写入 Warnings。
func (local *LocalProxySource) Prepare(ctx context.Context) (Contribution, error) {
	endpoint, err := settings.ParseEndpoint(local.configured.Endpoint)
	if err != nil {
		return Contribution{}, err
	}
	contribution := Contribution{BypassProcesses: slices.Clone(local.configured.BypassProcesses)}
	if command := local.configured.Launch.Command; command != "" {
		if _, err := os.Stat(command); err != nil {
			contribution.Warnings = append(contribution.Warnings, fmt.Sprintf("launch.command is not usable: %v", err))
		} else if err := local.startClient(ctx); err != nil {
			contribution.Warnings = append(contribution.Warnings, err.Error())
		}
	}
	if !IsReachable(ctx, endpoint.Address()) {
		contribution.Warnings = append(contribution.Warnings, fmt.Sprintf("%s is not accepting connections", endpoint.Address()))
	}
	if endpoint.IsLoopback() {
		local.addListeningProcesses(&contribution, endpoint.Port)
	}
	if adapter := local.configured.TunAdapter; adapter != "" && !local.directIsBound && local.adapterIsActive(adapter) {
		contribution.Warnings = append(contribution.Warnings, fmt.Sprintf("tun adapter %q is active, direct traffic will pass through this client", adapter))
	}
	if local.client == nil {
		contribution.Proxies = []map[string]any{newProxy(local.configured.Name, endpoint)}
	} else {
		contribution.BypassProcesses = appendProcesses(contribution.BypassProcesses, local.client.Processes())
		contribution.Provider = newFileProvider(local.configured)
		if _, err := local.readNodes(ctx); err != nil {
			// Ninja 2 的混合端口遵循它自己的分流规则，可能直连。不能用它代替固定节点。
			if local.configured.Client == settings.ClientNinja2 {
				contribution.Warnings = append(contribution.Warnings, err.Error())
				return contribution, writeProviderFile(local.dataDir, local.Name(), emptyNodeList)
			}
			contribution.Warnings = append(contribution.Warnings, fmt.Sprintf("nodes are unavailable, the whole client is used as one outlet for now: %v", err))
			// 仍然以节点列表的形式提供，之后读到节点时可以直接替换，不必重启 mihomo
			if _, err := local.writeNodes([]map[string]any{newProxy(wholeClientName, endpoint)}); err != nil {
				return Contribution{}, err
			}
		}
	}
	if endpoint.IsLoopback() && len(contribution.BypassProcesses) == 0 {
		contribution.Warnings = append(contribution.Warnings, "no process to bypass is known, set bypass_processes to avoid a traffic loop")
	}
	return contribution, nil
}

func newProxy(name string, endpoint settings.Endpoint) map[string]any {
	proxy := map[string]any{"name": name, "type": endpoint.Scheme, "server": endpoint.Host, "port": endpoint.Port}
	if endpoint.Scheme == "socks5" {
		proxy["udp"] = true
	}
	if endpoint.Username != "" {
		proxy["username"] = endpoint.Username
		proxy["password"] = endpoint.Password
	}
	return proxy
}

// startClient 启动没有运行的客户端，并等它准备好。
func (local *LocalProxySource) startClient(ctx context.Context) error {
	if local.launcher == nil {
		return nil
	}
	state, err := local.launcher.Ensure()
	if err != nil {
		return fmt.Errorf("cannot start the client: %w", err)
	}
	if state == launcher.StateRunning {
		return nil
	}
	local.logger.Info("started the client, waiting until it is ready", "source", local.Name())
	return local.waitReady(ctx)
}

func (local *LocalProxySource) waitReady(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, clientReadyTimeout)
	defer cancel()
	if local.client != nil {
		if err := local.client.WaitReady(ctx); err != nil {
			return fmt.Errorf("the client did not become ready: %w", err)
		}
		return nil
	}
	endpoint, err := settings.ParseEndpoint(local.configured.Endpoint)
	if err != nil {
		return err
	}
	for !IsReachable(ctx, endpoint.Address()) {
		select {
		case <-ctx.Done():
			return fmt.Errorf("the client did not open %s: %w", endpoint.Address(), ctx.Err())
		case <-time.After(reachablePollDelay):
		}
	}
	return nil
}

// reviveClient 重新启动中途退出的客户端，返回它现在是否可用。等它准备好可能要几十秒，所以放到后台进行。
func (local *LocalProxySource) reviveClient(ctx context.Context) (bool, error) {
	if local.launcher == nil {
		return true, nil
	}
	if local.isStarting.Load() {
		return false, nil
	}
	state, err := local.launcher.Revive()
	if err != nil {
		return false, fmt.Errorf("cannot start the client again: %w", err)
	}
	if state == launcher.StateStarted {
		local.logger.Warn("the client had stopped, it was started again", "source", local.Name())
		local.isStarting.Store(true)
		go func() {
			defer local.isStarting.Store(false)
			if err := local.waitReady(context.WithoutCancel(ctx)); err != nil {
				local.logger.Warn("the client needs attention", "source", local.Name(), "error", err)
			}
		}()
	}
	return state == launcher.StateRunning, nil
}

// EndSession 只处理由本程序启动的客户端，其余的由它们自己负责。
func (local *LocalProxySource) EndSession(ctx context.Context) error {
	if local.launcher == nil || local.client == nil {
		return nil
	}
	return local.client.EndSession(ctx)
}

// Refresh 重新读取客户端的节点列表。客户端更新订阅后端口可能重新分配，不及时同步会连到别的节点。
func (local *LocalProxySource) Refresh(ctx context.Context) (bool, error) {
	isReady, err := local.reviveClient(ctx)
	if err != nil {
		return false, err
	}
	if !isReady {
		return false, ErrClientNotReady
	}
	if local.client == nil {
		return false, nil
	}
	return local.readNodes(ctx)
}

func (local *LocalProxySource) readNodes(ctx context.Context) (bool, error) {
	nodes, err := local.client.NodePorts(ctx)
	if err != nil {
		return false, err
	}
	proxies := make([]map[string]any, 0, len(nodes))
	for _, node := range nodes {
		proxies = append(proxies, newProxy(node.Name, settings.Endpoint{
			Scheme: "socks5", Host: "127.0.0.1", Port: node.Port, Username: node.Username, Password: node.Password,
		}))
	}
	return local.writeNodes(proxies)
}

func (local *LocalProxySource) writeNodes(proxies []map[string]any) (bool, error) {
	content, err := yaml.Marshal(map[string]any{"proxies": proxies})
	if err != nil {
		return false, fmt.Errorf("encode nodes: %w", err)
	}
	if bytes.Equal(content, local.written) {
		return false, nil
	}
	if err := writeProviderFile(local.dataDir, local.configured.Name, content); err != nil {
		return false, err
	}
	local.written = content
	return true, nil
}

func (local *LocalProxySource) addListeningProcesses(contribution *Contribution, port int) {
	detected, err := local.listProcesses(port)
	if err != nil && !errors.Is(err, errors.ErrUnsupported) {
		contribution.Warnings = append(contribution.Warnings, fmt.Sprintf("cannot detect the listening process: %v", err))
	}
	contribution.BypassProcesses = appendProcesses(contribution.BypassProcesses, detected)
}

func appendProcesses(existing, added []string) []string {
	for _, process := range added {
		isKnown := slices.ContainsFunc(existing, func(known string) bool { return strings.EqualFold(known, process) })
		if !isKnown && !strings.Contains(process, ",") {
			existing = append(existing, process)
		}
	}
	return existing
}

// IsReachable 表示现在能连上来源的端口。
func IsReachable(ctx context.Context, address string) bool {
	dialer := net.Dialer{Timeout: 2 * time.Second}
	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return false
	}
	connection.Close()
	return true
}
