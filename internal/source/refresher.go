package source

import (
	"context"
	"errors"
)

// ErrClientNotReady 表示客户端没有运行或者正在启动，节点列表保持不变，过一会儿再读取。
var ErrClientNotReady = errors.New("the client is not ready")

// Refresher 是节点列表会在运行期间变化、并且需要本程序主动读取的来源。
type Refresher interface {
	// Refresh 重新读取节点列表，返回列表是否有变化
	Refresh(ctx context.Context) (bool, error)
}
