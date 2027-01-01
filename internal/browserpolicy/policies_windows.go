package browserpolicy

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
)

// 只允许经过代理发送 UDP，没有代理时改用 TCP。实测设置之后，网页得不到任何地址
const protectedValue = "disable_non_proxied_udp"

// policy 是一个浏览器的组策略，同一种设置在两个浏览器里的名称不同。
type policy struct {
	path string
	name string
}

// Policies 是要一起修改的组策略。改动需要管理员权限，读取不需要。
type Policies struct {
	hive  registry.Key
	items []policy
}

func New() Policies {
	return newPolicies(registry.LOCAL_MACHINE, `SOFTWARE\Policies`)
}

func newPolicies(hive registry.Key, root string) Policies {
	return Policies{hive: hive, items: []policy{
		{path: root + `\Google\Chrome`, name: "WebRtcIPHandling"},
		{path: root + `\Microsoft\Edge`, name: "WebRtcLocalhostIpHandling"},
	}}
}

// State 在只设置了一部分时返回关闭，这样用户再打开一次就能补全。
func (policies Policies) State() (status.BrowserProtection, error) {
	protected := 0
	for _, item := range policies.items {
		value, err := policies.read(item)
		if err != nil {
			return "", err
		}
		switch value {
		case "":
		case protectedValue:
			protected++
		default:
			return status.BrowserProtectionManaged, nil
		}
	}
	if protected == len(policies.items) {
		return status.BrowserProtectionOn, nil
	}
	return status.BrowserProtectionOff, nil
}

// Set 打开或关闭保护，由 Windows 请用户授权。用户拒绝时返回 status.ErrElevationRefused。
func (policies Policies) Set(isOn bool) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate this program: %w", err)
	}
	wanted := turnOff
	if isOn {
		wanted = turnOn
	}
	exitCode, err := platform.RunElevated(executable, []string{Subcommand, wanted})
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return status.ErrElevationRefused
	}
	if err != nil {
		return err
	}
	if exitCode != 0 {
		return fmt.Errorf("the browser policies were not changed, exit code %d", exitCode)
	}
	return nil
}

// apply 不动其他软件设置的内容。
func (policies Policies) apply(isOn bool) error {
	for _, item := range policies.items {
		value, err := policies.read(item)
		if err != nil {
			return err
		}
		switch {
		case isOn && value == "":
			err = policies.write(item)
		case !isOn && value == protectedValue:
			err = policies.remove(item)
		}
		if err != nil {
			return fmt.Errorf("change the browser policy %s: %w", item.name, err)
		}
	}
	return nil
}

func (policies Policies) read(item policy) (string, error) {
	key, err := registry.OpenKey(policies.hive, item.path, registry.QUERY_VALUE)
	if err == nil {
		defer key.Close()
		var value string
		if value, _, err = key.GetStringValue(item.name); err == nil {
			return value, nil
		}
	}
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return "", fmt.Errorf("read the browser policy %s: %w", item.name, err)
}

func (policies Policies) write(item policy) error {
	key, _, err := registry.CreateKey(policies.hive, item.path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(item.name, protectedValue)
}

// remove 连同空的键一起删除，否则浏览器可能一直显示由管理员管理。
func (policies Policies) remove(item policy) error {
	key, err := registry.OpenKey(policies.hive, item.path, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(item.name); err != nil {
		return err
	}
	information, err := key.Stat()
	if err != nil || information.ValueCount > 0 || information.SubKeyCount > 0 {
		return err
	}
	return registry.DeleteKey(policies.hive, item.path)
}
