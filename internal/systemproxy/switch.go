package systemproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
)

// record 保存在文件里，异常退出之后也能恢复原来的设置。
type record struct {
	// IsWanted 表示用户打开了开关，下次启动时会再次打开
	IsWanted bool `json:"is_wanted"`
	// Address 是写入系统的地址，修改监听端口之后仍能认出以前写入的设置
	Address string `json:"address"`
	// Previous 是打开之前的设置，恢复之后为空
	Previous *Settings `json:"previous"`
}

// Switch 让系统代理指向本程序，关闭或退出时恢复原来的设置。
//
// 打开期间如果被用户或其他程序改掉，既不抢回来，也不写回旧设置，因为那是更晚的决定。
type Switch struct {
	mutex      sync.Mutex
	access     Access
	address    string
	recordPath string
	record     record
	isClosed   bool
}

// New 创建操作当前系统的开关，address 是本程序的代理入口。
func New(address, recordPath string) *Switch {
	return NewWithAccess(systemAccess{}, address, recordPath)
}

func NewWithAccess(access Access, address, recordPath string) *Switch {
	return &Switch{access: access, address: address, recordPath: recordPath}
}

// Load 读取上次运行留下的记录，不改动系统代理。
func (proxySwitch *Switch) Load() error {
	proxySwitch.mutex.Lock()
	defer proxySwitch.mutex.Unlock()
	content, err := os.ReadFile(proxySwitch.recordPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the system proxy record: %w", err)
	}
	var loaded record
	// 内容损坏时按没有记录处理，恢复时只会停用代理
	if json.Unmarshal(content, &loaded) == nil {
		proxySwitch.record = loaded
	}
	return nil
}

func (proxySwitch *Switch) TurnOn() error {
	proxySwitch.mutex.Lock()
	defer proxySwitch.mutex.Unlock()
	return proxySwitch.turnOn()
}

// Resume 重新打开上次退出时还开着的开关，返回是否打开。
// 用户自己填写了本程序的地址，或者记录丢失时，也由它接管，这样退出时才会停用。
func (proxySwitch *Switch) Resume() (bool, error) {
	proxySwitch.mutex.Lock()
	defer proxySwitch.mutex.Unlock()
	if !proxySwitch.record.IsWanted {
		current, err := proxySwitch.access.Read()
		if err != nil || !proxySwitch.isOurs(current) {
			return false, nil
		}
	}
	err := proxySwitch.turnOn()
	return err == nil, err
}

func (proxySwitch *Switch) TurnOff() error {
	proxySwitch.mutex.Lock()
	defer proxySwitch.mutex.Unlock()
	if _, err := proxySwitch.restore(); err != nil {
		return err
	}
	return proxySwitch.save(record{})
}

// Close 在退出前恢复原来的设置，返回是否恢复，之后不能再打开。开关的状态会保留到下次启动，被别人改掉的除外。
func (proxySwitch *Switch) Close() (bool, error) {
	proxySwitch.mutex.Lock()
	defer proxySwitch.mutex.Unlock()
	proxySwitch.isClosed = true
	return proxySwitch.pause()
}

// Pause 暂时恢复原来的设置，代理可以使用之后由 Resume 重新打开。
func (proxySwitch *Switch) Pause() (bool, error) {
	proxySwitch.mutex.Lock()
	defer proxySwitch.mutex.Unlock()
	return proxySwitch.pause()
}

func (proxySwitch *Switch) pause() (bool, error) {
	// 没有记录就不是本实例打开的，可能属于使用同一端口的另一个实例
	if proxySwitch.record.Previous == nil {
		return false, nil
	}
	isRestored, err := proxySwitch.restore()
	if err != nil {
		return false, err
	}
	return isRestored, proxySwitch.save(record{IsWanted: isRestored})
}

func (proxySwitch *Switch) State() status.SystemProxy {
	proxySwitch.mutex.Lock()
	defer proxySwitch.mutex.Unlock()
	current, err := proxySwitch.access.Read()
	if err != nil {
		return status.SystemProxy{State: status.SystemProxyUnavailable}
	}
	described := status.SystemProxy{State: status.SystemProxyOff, Server: current.activeServer()}
	if proxySwitch.isOurs(current) {
		described.State = status.SystemProxyOn
	} else if proxySwitch.record.Previous != nil {
		described.State = status.SystemProxyReplaced
	}
	return described
}

func (proxySwitch *Switch) turnOn() error {
	if proxySwitch.isClosed {
		return status.ErrNotReady
	}
	current, err := proxySwitch.access.Read()
	if err != nil {
		return fmt.Errorf("read the system proxy: %w", err)
	}
	former, previous := proxySwitch.record, proxySwitch.settingsBefore(current)
	// 必须先保存再改动，改动之后程序随时可能被强制结束
	if err := proxySwitch.save(record{IsWanted: true, Address: proxySwitch.address, Previous: &previous}); err != nil {
		return err
	}
	if err := proxySwitch.apply(); err != nil {
		return errors.Join(err, proxySwitch.access.Write(previous), proxySwitch.save(former))
	}
	return nil
}

func (proxySwitch *Switch) apply() error {
	if err := proxySwitch.access.Write(Settings{Flags: flagDirect | flagProxy, Server: proxySwitch.address, Bypass: bypassList()}); err != nil {
		return fmt.Errorf("change the system proxy: %w", err)
	}
	applied, err := proxySwitch.access.Read()
	if err != nil {
		return fmt.Errorf("read the system proxy: %w", err)
	}
	if applied.activeServer() != proxySwitch.address {
		return status.ErrSystemProxyManaged
	}
	return nil
}

// restore 恢复打开之前的设置，已经被别人改掉时不处理并返回假。
func (proxySwitch *Switch) restore() (bool, error) {
	current, err := proxySwitch.access.Read()
	if err != nil {
		return false, fmt.Errorf("read the system proxy: %w", err)
	}
	if !proxySwitch.isOurs(current) {
		return false, nil
	}
	if err := proxySwitch.access.Write(proxySwitch.settingsBefore(current)); err != nil {
		return false, fmt.Errorf("restore the system proxy: %w", err)
	}
	return true, nil
}

func (proxySwitch *Switch) isOurs(current Settings) bool {
	server := current.activeServer()
	return server != "" && (server == proxySwitch.address || server == proxySwitch.record.Address)
}

// settingsBefore 返回打开之前的设置。用户自己填写本程序的地址时没有记录，恢复时只停用代理。
func (proxySwitch *Switch) settingsBefore(current Settings) Settings {
	if !proxySwitch.isOurs(current) {
		return current
	}
	if proxySwitch.record.Previous != nil {
		return *proxySwitch.record.Previous
	}
	return current.withoutProxy()
}

func (proxySwitch *Switch) save(next record) error {
	content, err := json.MarshalIndent(next, "", "  ")
	if err == nil {
		err = platform.ReplaceFile(proxySwitch.recordPath, content)
	}
	if err != nil {
		return fmt.Errorf("save the system proxy record: %w", err)
	}
	proxySwitch.record = next
	return nil
}
