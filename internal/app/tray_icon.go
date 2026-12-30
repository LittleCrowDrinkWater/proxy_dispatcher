package app

import (
	_ "embed"
	"errors"

	"proxy_dispatcher/internal/platform"
)

// trayImages 与页面图标 internal/web/static/icon.svg 是同一个图形。
//
//go:embed tray_icon.ico
var trayImages []byte

// showTrayIcon 显示点击后打开页面的托盘图标，返回移除它的函数。页面不可用时不显示。
func (dispatcher *Dispatcher) showTrayIcon(pageAddress string) func() {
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
	hide, err := icon.Show()
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) {
			dispatcher.logger.Warn("the tray icon is not available", "error", err)
		}
		return func() {}
	}
	return hide
}
