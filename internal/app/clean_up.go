package app

import (
	"context"
	"sync"
	"time"

	"proxy_dispatcher/internal/source"
)

const clientStopTimeout = 3 * time.Second

// cleanUp 先恢复系统代理再结束 mihomo，否则跟随系统代理的程序会有一段时间连不上网络。
// 平时退出不影响其他客户端，注销和关机时才让由本程序启动的客户端一起收尾。
func (dispatcher *Dispatcher) cleanUp(isSessionEnding bool) {
	isRestored, err := dispatcher.systemProxy.Close()
	if err != nil {
		dispatcher.logger.Error("the system proxy was not restored, turn it off in the system settings if websites do not open", "error", err)
	} else if isRestored {
		dispatcher.logger.Info("system proxy restored to the previous settings")
	}
	// 系统关机时只等几秒，所以同时进行
	var group sync.WaitGroup
	if isSessionEnding {
		group.Go(dispatcher.endClientSessions)
	}
	if dispatcher.process != nil {
		dispatcher.process.Stop(stopGrace)
	}
	group.Wait()
}

func (dispatcher *Dispatcher) endClientSessions() {
	ctx, cancel := context.WithTimeout(context.Background(), clientStopTimeout)
	defer cancel()
	for _, created := range dispatcher.sources {
		ender, needsEnding := created.Source.(source.SessionEnder)
		if !needsEnding {
			continue
		}
		if err := ender.EndSession(ctx); err != nil {
			dispatcher.logger.Warn("the client may leave its system settings behind", "source", created.Name(), "error", err)
		}
	}
}
