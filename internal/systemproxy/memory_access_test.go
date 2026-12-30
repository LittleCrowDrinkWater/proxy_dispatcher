package systemproxy

// memoryAccess 模拟系统设置。真实接口不能用于自动测试：写入虚构的连接名，
// 甚至在重定向的注册表里读取，都会改动正在使用的代理。
type memoryAccess struct {
	current    Settings
	readError  error
	writeError error
	isManaged  bool
}

func (memory *memoryAccess) Read() (Settings, error) {
	return memory.current, memory.readError
}

func (memory *memoryAccess) Write(settings Settings) error {
	if memory.writeError == nil && !memory.isManaged {
		memory.current = settings
	}
	return memory.writeError
}
