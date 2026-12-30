package app

import "slices"

// memoryAutostart 代替真实的开机启动登记，测试不能改动这台电脑的设置。
type memoryAutostart struct {
	arguments []string
	err       error
}

func (memory *memoryAutostart) Arguments() ([]string, error) {
	return slices.Clone(memory.arguments), memory.err
}

func (memory *memoryAutostart) Set(arguments []string) error {
	memory.arguments = slices.Clone(arguments)
	return memory.err
}

func (memory *memoryAutostart) Remove() error {
	memory.arguments = nil
	return memory.err
}
