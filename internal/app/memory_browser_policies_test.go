package app

import "proxy_dispatcher/internal/status"

// memoryBrowserPolicies 代替真实的组策略，测试不能请求授权，也不能改动浏览器的设置。
type memoryBrowserPolicies struct {
	state status.BrowserProtection
	err   error
}

func (memory *memoryBrowserPolicies) State() (status.BrowserProtection, error) {
	return memory.state, nil
}

func (memory *memoryBrowserPolicies) Set(isOn bool) error {
	if memory.err != nil {
		return memory.err
	}
	memory.state = status.BrowserProtectionOff
	if isOn {
		memory.state = status.BrowserProtectionOn
	}
	return nil
}
