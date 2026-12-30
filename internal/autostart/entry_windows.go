// Package autostart 登记登录 Windows 时要自动启动的程序。
package autostart

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	entryName   = "proxy_dispatcher"
	explorerKey = `Software\Microsoft\Windows\CurrentVersion`
)

// Entry 是当前用户的一项登记，不需要管理员权限，在任务管理器的「启动应用」里也能看到。
type Entry struct {
	name string
	// commands 保存要运行的命令
	commands string
	// approvals 保存用户在任务管理器里启用或停用的结果，没有记录表示启用
	approvals string
}

func New() Entry {
	return newEntry(explorerKey)
}

func newEntry(root string) Entry {
	return Entry{name: entryName, commands: root + `\Run`, approvals: root + `\Explorer\StartupApproved\Run`}
}

// Arguments 返回登录时运行的程序和参数，没有登记或者已被停用时为空。
func (entry Entry) Arguments() ([]string, error) {
	command, err := readValue(entry.commands, func(key registry.Key) (string, error) {
		text, _, err := key.GetStringValue(entry.name)
		return text, err
	})
	if err != nil || command == "" {
		return nil, err
	}
	approval, err := readValue(entry.approvals, func(key registry.Key) ([]byte, error) {
		content, _, err := key.GetBinaryValue(entry.name)
		return content, err
	})
	if err != nil {
		return nil, err
	}
	// 第一个字节是奇数表示停用
	if len(approval) > 0 && approval[0]%2 == 1 {
		return nil, nil
	}
	arguments, err := windows.DecomposeCommandLine(command)
	if err != nil {
		return nil, fmt.Errorf("read the autostart command: %w", err)
	}
	return arguments, nil
}

// Set 登记程序和参数，取代原来的登记。
func (entry Entry) Set(arguments []string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, entry.commands, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open the autostart settings: %w", err)
	}
	defer key.Close()
	if err := key.SetStringValue(entry.name, windows.ComposeCommandLine(arguments)); err != nil {
		return fmt.Errorf("save the autostart settings: %w", err)
	}
	// 以前在任务管理器里停用过的话，只登记命令不会生效
	return removeValue(entry.approvals, entry.name)
}

func (entry Entry) Remove() error {
	return errors.Join(removeValue(entry.commands, entry.name), removeValue(entry.approvals, entry.name))
}

// readValue 在键或者值不存在时返回零值。
func readValue[Value any](path string, read func(registry.Key) (Value, error)) (Value, error) {
	var none Value
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err == nil {
		defer key.Close()
		var value Value
		if value, err = read(key); err == nil {
			return value, nil
		}
	}
	if errors.Is(err, registry.ErrNotExist) {
		return none, nil
	}
	return none, fmt.Errorf("read the autostart settings: %w", err)
}

func removeValue(path, name string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err == nil {
		defer key.Close()
		err = key.DeleteValue(name)
	}
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("change the autostart settings: %w", err)
	}
	return nil
}
