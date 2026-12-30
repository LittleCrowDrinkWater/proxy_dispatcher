package app

import (
	"context"
	_ "embed"
	"errors"

	"proxy_dispatcher/internal/platform"
)

// trayImages 与页面图标 internal/web/static/icon.svg 是同一个图形。
//
//go:embed tray_icon.ico
var trayImages []byte

// showTrayIcon 显示点击后打开页面的托盘图标，需要用户处理时也由它弹出通知。返回移除它的函数，页面不可用时不显示。
func (dispatcher *Dispatcher) showTrayIcon(ctx context.Context, pageAddress string) func() {
	if !dispatcher.settings.TrayIcon || pageAddress == "" {
		return func() {}
	}
	icon := platform.TrayIcon{
		Tooltip: "proxy_dispatcher，点击打开页面",
		Images:  trayImages,
		OnClick: func() {
			if err := platform.OpenAddress(pageAddress); err != nil {
				dispatcher.logger.Error("cannot open the status page", "error", err)
			}
		},
	}
	shown, err := icon.Show()
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) {
			dispatcher.logger.Warn("the tray icon is not available", "error", err)
		}
		return func() {}
	}
	ctx, stopWatching := context.WithCancel(ctx)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		dispatcher.watchAlerts(ctx, shown.Notify)
	}()
	return func() {
		stopWatching()
		<-finished
		shown.Remove()
	}
}
