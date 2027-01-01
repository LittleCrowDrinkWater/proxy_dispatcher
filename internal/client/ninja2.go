package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"proxy_dispatcher/internal/settings"
)

// ninja2 只读取覆写脚本创建的组。组内顺序和监听端口来自同一次配置生成，
// 不能使用 /proxies 返回的映射顺序，也不能在分配端口之前过滤节点。
type ninja2 struct {
	address string
	keyFile string
	client  *http.Client
}

func newNinja2(address, dataDir string) (*ninja2, error) {
	endpoint, err := settings.ParseEndpoint(address)
	if err != nil || address != fmt.Sprintf("http://127.0.0.1:%d", endpoint.Port) {
		return nil, errors.New("invalid Ninja 2 controller address")
	}
	return &ninja2{
		address: address,
		// 控制器密钥属于这台电脑，不随来源导出。只向指定的回环端口发送。
		keyFile: filepath.Join(dataDir, fmt.Sprintf("ninja2_%d.key", endpoint.Port)),
		client: &http.Client{
			Timeout:       3 * time.Second,
			Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (ninja *ninja2) Processes() []string { return []string{"Ninja.exe", "inet.exe"} }

func (ninja *ninja2) WaitReady(ctx context.Context) error {
	return poll(ctx, func() (bool, error) {
		_, err := ninja.NodePorts(ctx)
		return err == nil, err
	})
}

// 专业模式下仅开启内核，系统代理、TUN 和会话退出都由各自的客户端管理。
func (ninja *ninja2) EndSession(context.Context) error { return nil }

func (ninja *ninja2) NodePorts(ctx context.Context) ([]NodePort, error) {
	key, err := os.ReadFile(ninja.keyFile)
	secret := strings.TrimSpace(strings.TrimPrefix(string(key), "\ufeff"))
	if err != nil || secret == "" || strings.ContainsAny(secret, "\r\n") {
		return nil, fmt.Errorf("check Ninja 2 controller key file %s", filepath.Base(ninja.keyFile))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ninja.address+"/proxies/PD_NINJA2", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	response, err := ninja.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("cannot reach Ninja 2 external controller")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Ninja 2 controller returned %d; check the controller key and scripts/ninja2.js", response.StatusCode)
	}
	var group struct {
		Type string   `json:"type"`
		All  []string `json:"all"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&group) != nil || group.Type != "Selector" || len(group.All) == 0 || len(group.All) > settings.Ninja2MaxNodes {
		return nil, errors.New("invalid Ninja 2 node group")
	}
	seen := make(map[string]bool, len(group.All))
	nodes := make([]NodePort, 0, len(group.All))
	for index, name := range group.All {
		// SOCKS5 的密码长度只有一个字节。名称只用于防止节点换位，不是账号凭据。
		if strings.TrimSpace(name) == "" || len(name) > 255 || seen[name] {
			return nil, errors.New("invalid or duplicate Ninja 2 node name")
		}
		seen[name] = true
		nodes = append(nodes, NodePort{Name: name, Port: settings.Ninja2FirstPort + index, Username: "dispatcher", Password: name})
	}
	return nodes, nil
}
