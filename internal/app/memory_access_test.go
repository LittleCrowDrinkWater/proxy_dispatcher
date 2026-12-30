package app

import (
	"sync"

	"proxy_dispatcher/internal/systemproxy"
)

// memoryAccess 代替真实的系统代理设置，每次写入之前调用 onWrite。
type memoryAccess struct {
	mutex   sync.Mutex
	current systemproxy.Settings
	onWrite func()
}

func (memory *memoryAccess) Read() (systemproxy.Settings, error) {
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	return memory.current, nil
}

func (memory *memoryAccess) Write(settings systemproxy.Settings) error {
	if memory.onWrite != nil {
		memory.onWrite()
	}
	memory.mutex.Lock()
	defer memory.mutex.Unlock()
	memory.current = settings
	return nil
}
