package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	ninjaRequestTimeout = 30 * time.Second
	ninjaPollInterval   = 300 * time.Millisecond
	// 节点端口迟迟没有打开时不再等，读取节点时会重新打开
	ninjaNodePortTimeout = 15 * time.Second
)

// Ninja 使用 NinjaDesktop 后台的本地接口。该接口没有公开文档，升级后可能变化，
// 调用方必须能在出错时退回单端口方式。
type Ninja struct {
	address  string
	readOnly bool
	client   *http.Client
}

func NewNinja(address string, readOnly bool) *Ninja {
	return &Ninja{
		address:  strings.TrimSuffix(address, "/"),
		readOnly: readOnly,
		// 不读取环境变量里的代理设置，否则控制请求会被送进代理
		client: &http.Client{Timeout: ninjaRequestTimeout, Transport: &http.Transport{Proxy: nil}},
	}
}

// Processes 固定列出三个进程。节点端口的内核可能稍后才启动，不能依赖按端口查找。
func (ninja *Ninja) Processes() []string {
	return []string{"ninjadesktop.exe", "inet.exe", "ninja-windows-amd64.exe"}
}

// NodePorts 返回每个节点的端口，该功能没有运行时会先打开它。
func (ninja *Ninja) NodePorts(ctx context.Context) ([]NodePort, error) {
	status, err := ninja.connectorStatus(ctx)
	if err != nil {
		return nil, err
	}
	if !status.Running {
		if ninja.readOnly {
			return nil, errors.New("per-node ports are off, they will be turned on when the dispatcher runs")
		}
		if err := ninja.startConnector(ctx); err != nil {
			return nil, err
		}
		if status, err = ninja.connectorStatus(ctx); err != nil {
			return nil, err
		}
	}
	return status.nodePorts()
}

// startConnector 打开按节点开放端口的功能。实测这一步可能连带关闭 Ninja 的 TUN，需要恢复原状。
func (ninja *Ninja) startConnector(ctx context.Context) error {
	tunWasEnabled, err := ninja.isTunEnabled(ctx)
	if err != nil {
		return err
	}
	if err := ninja.request(ctx, http.MethodPost, "connector/start", nil); err != nil {
		return err
	}
	tunIsEnabled, err := ninja.isTunEnabled(ctx)
	if err != nil {
		return err
	}
	if tunWasEnabled && !tunIsEnabled {
		return ninja.request(ctx, http.MethodPost, "tun/enable", nil)
	}
	return nil
}

// WaitReady 等 Ninja 启动内核，并保证 TUN 与上次一致。
// 上次开着节点端口时，Ninja 启动后会自动重新打开它，而这一步会先关闭 TUN。
func (ninja *Ninja) WaitReady(ctx context.Context) error {
	var saved ninjaSavedState
	if err := poll(ctx, func() (bool, error) {
		err := ninja.request(ctx, http.MethodGet, "config", &saved)
		return err == nil, err
	}); err != nil {
		return err
	}
	if !saved.StartsKernel {
		return nil
	}
	if err := poll(ctx, func() (bool, error) { return ninja.isRunning(ctx, "kernel/status") }); err != nil {
		return fmt.Errorf("the kernel is not running: %w", err)
	}
	if saved.OpensNodePorts {
		portContext, cancel := context.WithTimeout(ctx, ninjaNodePortTimeout)
		defer cancel()
		_ = poll(portContext, func() (bool, error) { return ninja.isRunning(portContext, "connector/status") })
	}
	if !saved.UsesTun {
		return nil
	}
	isEnabled, err := ninja.isTunEnabled(ctx)
	if err != nil || isEnabled {
		return err
	}
	return ninja.request(ctx, http.MethodPost, "tun/enable", nil)
}

// EndSession 停止内核，它会借此恢复系统 DNS。平时由 Ninja 的桌面外壳负责，后台方式运行时没有外壳。
func (ninja *Ninja) EndSession(ctx context.Context) error {
	return ninja.request(ctx, http.MethodPost, "kernel/stop", nil)
}

func (ninja *Ninja) isRunning(ctx context.Context, path string) (bool, error) {
	var status struct {
		Running bool `json:"running"`
	}
	err := ninja.request(ctx, http.MethodGet, path, &status)
	return status.Running, err
}

// poll 反复执行 check 直到它返回真，超时后返回最后一次的错误。
func poll(ctx context.Context, check func() (bool, error)) error {
	var lastError error
	for {
		isDone, err := check()
		if isDone {
			return nil
		}
		if ctx.Err() == nil {
			lastError = err
		}
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), lastError)
		case <-time.After(ninjaPollInterval):
		}
	}
}

func (ninja *Ninja) connectorStatus(ctx context.Context) (ninjaConnectorStatus, error) {
	var status ninjaConnectorStatus
	err := ninja.request(ctx, http.MethodGet, "connector/status", &status)
	return status, err
}

func (ninja *Ninja) isTunEnabled(ctx context.Context) (bool, error) {
	var status struct {
		Enabled bool `json:"tun_enabled"`
	}
	err := ninja.request(ctx, http.MethodGet, "tun/status", &status)
	return status.Enabled, err
}

func (ninja *Ninja) request(ctx context.Context, method, path string, result any) error {
	request, err := http.NewRequestWithContext(ctx, method, ninja.address+"/api/"+path, nil)
	if err != nil {
		return fmt.Errorf("ninja %s: %w", path, err)
	}
	response, err := ninja.client.Do(request)
	if err != nil {
		return fmt.Errorf("ninja %s: %w", path, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("ninja %s: server returned %d", path, response.StatusCode)
	}
	if result == nil {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(result); err != nil {
		return fmt.Errorf("ninja %s: decode response: %w", path, err)
	}
	return nil
}
