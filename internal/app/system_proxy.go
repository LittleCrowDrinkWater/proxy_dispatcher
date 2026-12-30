package app

import (
	"context"

	"proxy_dispatcher/internal/status"
)

// SetSystemProxy 打开或关闭系统代理。启动完成之前不能打开，否则跟随系统代理的程序会连不上网络。
func (dispatcher *Dispatcher) SetSystemProxy(_ context.Context, isOn bool) error {
	if !isOn {
		if err := dispatcher.systemProxy.TurnOff(); err != nil {
			return err
		}
		dispatcher.logger.Info("system proxy turned off")
		return nil
	}
	if !dispatcher.isReady() {
		return status.ErrNotReady
	}
	if err := dispatcher.systemProxy.TurnOn(); err != nil {
		return err
	}
	dispatcher.logger.Info("system proxy turned on")
	return nil
}

func (dispatcher *Dispatcher) resumeSystemProxy() {
	isOn, err := dispatcher.systemProxy.Resume()
	if err != nil {
		dispatcher.logger.Error("cannot turn on the system proxy", "error", err)
	} else if isOn {
		dispatcher.logger.Info("system proxy turned on again, it was on when the program last exited")
	}
}
