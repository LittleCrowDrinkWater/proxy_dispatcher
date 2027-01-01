package mihomo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"proxy_dispatcher/internal/outlet"
)

const controllerTimeout = 15 * time.Second

// ErrOutletNotFound 表示策略组中没有这个出口，通常是节点列表刚刚更新。
var ErrOutletNotFound = errors.New("outlet does not exist in the core")

type Controller struct {
	baseURL string
	secret  string
	client  *http.Client
	// watcher 没有超时，用于持续推送的接口
	watcher *http.Client
}

func NewController(baseURL, secret string) *Controller {
	// 不读取环境变量里的代理设置，否则控制请求会被送进代理
	transport := &http.Transport{Proxy: nil}
	return &Controller{
		baseURL: baseURL,
		secret:  secret,
		client:  &http.Client{Timeout: controllerTimeout, Transport: transport},
		watcher: &http.Client{Transport: transport},
	}
}

func (controller *Controller) Version(ctx context.Context) (string, error) {
	var response struct {
		Version string `json:"version"`
	}
	err := controller.request(ctx, http.MethodGet, "/version", nil, &response)
	return response.Version, err
}

// ProviderNodes 返回每个订阅当前包含的节点，按订阅名称分组。
func (controller *Controller) ProviderNodes(ctx context.Context) (map[string][]ProviderNode, error) {
	var response struct {
		Providers map[string]struct {
			VehicleType string         `json:"vehicleType"`
			Proxies     []ProviderNode `json:"proxies"`
		} `json:"providers"`
	}
	if err := controller.request(ctx, http.MethodGet, "/providers/proxies", nil, &response); err != nil {
		return nil, err
	}
	nodes := make(map[string][]ProviderNode)
	for name, provider := range response.Providers {
		// mihomo 会为每个策略组附带一个 Compatible 类型的条目，它们不是订阅
		if provider.VehicleType != "Compatible" {
			nodes[name] = provider.Proxies
		}
	}
	return nodes, nil
}

func (controller *Controller) SelectedOutlet(ctx context.Context, group string) (string, error) {
	var response struct {
		Now string `json:"now"`
	}
	err := controller.request(ctx, http.MethodGet, "/proxies/"+url.PathEscape(group), nil, &response)
	return response.Now, err
}

func (controller *Controller) SelectOutlet(ctx context.Context, group, outletName string) error {
	err := controller.request(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), map[string]string{"name": outletName}, nil)
	if failure, isStatus := errors.AsType[*StatusError](err); isStatus && failure.Status == http.StatusBadRequest {
		return fmt.Errorf("%w: %s", ErrOutletNotFound, outletName)
	}
	return err
}

// MeasureDelay 测量经出口访问一个地址的耗时，出口没有响应时返回零。
func (controller *Controller) MeasureDelay(ctx context.Context, target outlet.Outlet, address string, timeout time.Duration) (time.Duration, error) {
	path := "/proxies/" + url.PathEscape(target.Name) + "/delay"
	if target.Kind == outlet.KindNode {
		path = "/providers/proxies/" + url.PathEscape(target.Source) + "/" + url.PathEscape(target.Name) + "/healthcheck"
	}
	query := url.Values{"url": {address}, "timeout": {strconv.FormatInt(timeout.Milliseconds(), 10)}}
	var response struct {
		Delay int `json:"delay"`
	}
	err := controller.request(ctx, http.MethodGet, path+"?"+query.Encode(), nil, &response)
	if _, isStatus := errors.AsType[*StatusError](err); isStatus {
		return 0, nil
	}
	return time.Duration(response.Delay) * time.Millisecond, err
}

// ReloadProvider 让 mihomo 重新读取一个来源的节点。
func (controller *Controller) ReloadProvider(ctx context.Context, name string) error {
	return controller.request(ctx, http.MethodPut, "/providers/proxies/"+url.PathEscape(name), nil, nil)
}

// ReloadConfig 让 mihomo 换用新的配置，不断开已有的连接。配置有误时返回错误，继续使用原来的。
func (controller *Controller) ReloadConfig(ctx context.Context, content []byte) error {
	return controller.request(ctx, http.MethodPut, "/configs?force=false", map[string]string{"payload": string(content)}, nil)
}

// ReloadRuleSet 让 mihomo 重新读取一个规则文件。它会跳过写错的规则，仍然返回成功。
func (controller *Controller) ReloadRuleSet(ctx context.Context, name string) error {
	return controller.request(ctx, http.MethodPut, "/providers/rules/"+url.PathEscape(name), nil, nil)
}

// CloseConnections 关闭策略组中没有使用 keptOutlet 的连接，让程序立即经新出口重连。
func (controller *Controller) CloseConnections(ctx context.Context, group, keptOutlet string) error {
	connections, err := controller.Connections(ctx)
	if err != nil {
		return err
	}
	for _, connection := range connections {
		if !slices.Contains(connection.Chains, group) || slices.Contains(connection.Chains, keptOutlet) {
			continue
		}
		if err := controller.CloseConnection(ctx, connection.ID); err != nil {
			return err
		}
	}
	return nil
}

// Connections 返回正在转发的全部连接，包括检测产生的。
func (controller *Controller) Connections(ctx context.Context) ([]Connection, error) {
	var response struct {
		Connections []Connection `json:"connections"`
	}
	err := controller.request(ctx, http.MethodGet, "/connections", nil, &response)
	return response.Connections, err
}

// QueryText 让 mihomo 按它的 DNS 设置查询域名的文字记录，多条记录用换行隔开。
func (controller *Controller) QueryText(ctx context.Context, domain string) (string, error) {
	var response struct {
		Answer []struct {
			Data string `json:"data"`
		} `json:"Answer"`
	}
	err := controller.request(ctx, http.MethodGet, "/dns/query?"+url.Values{"name": {domain}, "type": {"TXT"}}.Encode(), nil, &response)
	lines := make([]string, 0, len(response.Answer))
	for _, answer := range response.Answer {
		lines = append(lines, answer.Data)
	}
	return strings.Join(lines, "\n"), err
}

// CloseConnection 关闭一条连接，它刚好自己结束时不算失败。
func (controller *Controller) CloseConnection(ctx context.Context, id string) error {
	err := controller.request(ctx, http.MethodDelete, "/connections/"+url.PathEscape(id), nil, nil)
	if _, isStatus := errors.AsType[*StatusError](err); isStatus {
		return nil
	}
	return err
}

func (controller *Controller) Rules(ctx context.Context) ([]Rule, error) {
	var response struct {
		Rules []Rule `json:"rules"`
	}
	err := controller.request(ctx, http.MethodGet, "/rules", nil, &response)
	return response.Rules, err
}

// WatchTraffic 每秒收到一次流量，直到 ctx 被取消或 mihomo 退出。
func (controller *Controller) WatchTraffic(ctx context.Context, handle func(TrafficSample)) error {
	return watch(ctx, controller, "/traffic", handle)
}

// WatchLogs 接收 info 及以上级别的日志，不受 mihomo 配置里日志级别的限制。
func (controller *Controller) WatchLogs(ctx context.Context, handle func(LogLine)) error {
	return watch(ctx, controller, "/logs?level=info", handle)
}

func watch[T any](ctx context.Context, controller *Controller, path string, handle func(T)) error {
	response, err := controller.send(ctx, controller.watcher, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	for decoder := json.NewDecoder(response.Body); ; {
		var item T
		if err := decoder.Decode(&item); err != nil {
			return fmt.Errorf("watch %s: %w", path, err)
		}
		handle(item)
	}
}

func (controller *Controller) request(ctx context.Context, method, path string, payload, result any) error {
	response, err := controller.send(ctx, controller.client, method, path, payload)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if result == nil {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(result); err != nil {
		return fmt.Errorf("decode controller response: %w", err)
	}
	return nil
}

func (controller *Controller) send(ctx context.Context, client *http.Client, method, path string, payload any) (*http.Response, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("encode controller request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, controller.baseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("create controller request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+controller.secret)
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call controller: %w", err)
	}
	if response.StatusCode >= http.StatusBadRequest {
		defer response.Body.Close()
		message, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return nil, &StatusError{Method: method, Path: path, Status: response.StatusCode, Message: string(bytes.TrimSpace(message))}
	}
	return response, nil
}
