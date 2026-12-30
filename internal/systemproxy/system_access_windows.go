package systemproxy

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	optionRefresh              = 37
	optionPerConnection        = 75
	optionProxySettingsChanged = 95

	connectionFlags       = 1
	connectionServer      = 2
	connectionBypass      = 3
	connectionActualFlags = 10
)

var (
	wininet     = windows.NewLazySystemDLL("wininet.dll")
	queryOption = wininet.NewProc("InternetQueryOptionW")
	setOption   = wininet.NewProc("InternetSetOptionW")
	globalFree  = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
)

// connectionOption 的 value 可能是数值，也可能是字符串的地址，由 identifier 决定。
type connectionOption struct {
	identifier uint32
	value      uint64
}

type connectionOptionList struct {
	size       uint32
	connection *uint16
	count      uint32
	failed     uint32
	options    *connectionOption
}

// systemAccess 读写局域网连接的设置，connection 为空就表示局域网。
// 不能填写其他连接名：即使那个连接不存在，Windows 也会短暂改掉正在生效的代理。
type systemAccess struct{}

func (systemAccess) Read() (Settings, error) {
	options := []connectionOption{{identifier: connectionActualFlags}, {identifier: connectionServer}, {identifier: connectionBypass}}
	list := newOptionList(options)
	size := list.size
	succeeded, _, err := queryOption.Call(0, optionPerConnection, uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&size)))
	runtime.KeepAlive(options)
	if succeeded == 0 {
		return Settings{}, fmt.Errorf("InternetQueryOption: %w", err)
	}
	return Settings{Flags: uint32(options[0].value), Server: takeText(&options[1]), Bypass: takeText(&options[2])}, nil
}

func (systemAccess) Write(settings Settings) error {
	var pinner runtime.Pinner
	defer pinner.Unpin()
	options := []connectionOption{{identifier: connectionFlags, value: uint64(settings.Flags)}}
	for _, item := range []struct {
		identifier uint32
		text       string
	}{{connectionServer, settings.Server}, {connectionBypass, settings.Bypass}} {
		text, err := windows.UTF16PtrFromString(item.text)
		if err != nil {
			return err
		}
		pinner.Pin(text)
		options = append(options, connectionOption{identifier: item.identifier, value: uint64(uintptr(unsafe.Pointer(text)))})
	}
	list := newOptionList(options)
	succeeded, _, err := setOption.Call(0, optionPerConnection, uintptr(unsafe.Pointer(&list)), uintptr(list.size))
	runtime.KeepAlive(options)
	if succeeded == 0 {
		return fmt.Errorf("InternetSetOption: %w", err)
	}
	// 通知正在运行的程序重新读取，失败时它们重启后也会读到新设置
	_, _, _ = setOption.Call(0, optionProxySettingsChanged, 0, 0)
	_, _, _ = setOption.Call(0, optionRefresh, 0, 0)
	return nil
}

func newOptionList(options []connectionOption) connectionOptionList {
	list := connectionOptionList{count: uint32(len(options)), options: &options[0]}
	list.size = uint32(unsafe.Sizeof(list))
	return list
}

// takeText 读出系统分配的字符串并释放它。
func takeText(option *connectionOption) string {
	text := *(**uint16)(unsafe.Pointer(&option.value))
	if text == nil {
		return ""
	}
	defer globalFree.Call(uintptr(unsafe.Pointer(text)))
	return windows.UTF16PtrToString(text)
}
