package app

import (
	"context"
	"strings"
	"time"
)

const alertCheckInterval = 5 * time.Second

// watchAlerts 在有事情需要用户处理时调用 notify，平时的切换不打扰用户。
func (dispatcher *Dispatcher) watchAlerts(ctx context.Context, notify func(title, text string)) {
	tracker := newAlertTracker()
	for sleep(ctx, alertCheckInterval) == nil {
		var lines []string
		for _, due := range tracker.due(collectAlerts(dispatcher.Snapshot()), time.Now()) {
			dispatcher.logger.Info("notified the user", "subject", due.subject)
			lines = append(lines, due.text)
		}
		if len(lines) > 0 {
			notify("代理需要你处理", strings.Join(append(lines, "点这里打开页面。"), "\n"))
		}
	}
}
