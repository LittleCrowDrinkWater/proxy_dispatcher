package source

import "context"

// SessionEnder 是在注销或关机之前需要收尾的来源。
type SessionEnder interface {
	EndSession(ctx context.Context) error
}
