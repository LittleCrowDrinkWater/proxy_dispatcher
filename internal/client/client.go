package client

import (
	"context"
	"fmt"

	"proxy_dispatcher/internal/settings"
)

// Client 是能够为每个节点单独开放端口的代理客户端。
type Client interface {
	NodePorts(ctx context.Context) ([]NodePort, error)
	// Processes 返回客户端所有会联网的进程，它们都不能经过代理
	Processes() []string
	// WaitReady 在启动客户端之后调用，一直等到它恢复到上次的状态
	WaitReady(ctx context.Context) error
	// EndSession 在注销或关机之前调用，让客户端恢复它改动过的系统设置
	EndSession(ctx context.Context) error
}

// New 创建客户端的接口，readOnly 为真时不会改动客户端的任何设置。
func New(kind settings.ClientKind, address, dataDir string, readOnly bool) (Client, error) {
	switch kind {
	case settings.ClientNinja:
		return NewNinja(address, readOnly), nil
	case settings.ClientNinja2:
		return newNinja2(address, dataDir)
	default:
		return nil, fmt.Errorf("unknown client %q", kind)
	}
}
