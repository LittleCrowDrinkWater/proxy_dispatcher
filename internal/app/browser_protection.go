package app

import "proxy_dispatcher/internal/status"

// browserPolicies 是浏览器的组策略，测试时换成不影响系统的实现。
type browserPolicies interface {
	State() (status.BrowserProtection, error)
	Set(isOn bool) error
}

func (dispatcher *Dispatcher) BrowserProtection() (status.BrowserProtection, error) {
	return dispatcher.browserPolicies.State()
}

// SetBrowserProtection 每次改动都要等用户在 Windows 的提示里授权。
func (dispatcher *Dispatcher) SetBrowserProtection(isOn bool) error {
	// 等待授权时再次点击不能弹出第二个授权窗口
	if !dispatcher.browserPolicyChange.TryLock() {
		return status.ErrNotReady
	}
	defer dispatcher.browserPolicyChange.Unlock()
	if err := dispatcher.browserPolicies.Set(isOn); err != nil {
		return err
	}
	dispatcher.logger.Info("changed the browser protection", "is_on", isOn)
	return nil
}
