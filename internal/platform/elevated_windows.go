package platform

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 依次表示返回进程句柄、等系统处理完再返回，以及出错时不弹窗
const elevatedRunFlags = 0x40 | 0x100 | 0x400

var shellExecuteEx = shell32.NewProc("ShellExecuteExW")

type shellExecuteInfo struct {
	size       uint32
	flags      uint32
	window     uintptr
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instance   uintptr
	itemList   uintptr
	className  *uint16
	classKey   uintptr
	hotKey     uint32
	icon       uintptr
	process    windows.Handle
}

// RunElevated 以管理员权限运行程序并返回它的退出码，运行前由 Windows 请用户授权。
// 用户拒绝时返回 windows.ERROR_CANCELLED。
func RunElevated(path string, arguments []string) (uint32, error) {
	// 授权界面可能用到 COM，它按线程初始化
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	info := shellExecuteInfo{flags: elevatedRunFlags, show: windows.SW_HIDE}
	info.size = uint32(unsafe.Sizeof(info))
	for target, text := range map[**uint16]string{&info.verb: "runas", &info.file: path, &info.parameters: windows.ComposeCommandLine(arguments)} {
		encoded, err := windows.UTF16PtrFromString(text)
		if err != nil {
			return 0, err
		}
		*target = encoded
	}
	if succeeded, _, err := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); succeeded == 0 {
		return 0, fmt.Errorf("run with administrator rights: %w", err)
	}
	defer windows.CloseHandle(info.process)
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return 0, fmt.Errorf("wait for the elevated program: %w", err)
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(info.process, &exitCode); err != nil {
		return 0, fmt.Errorf("read the exit code: %w", err)
	}
	return exitCode, nil
}

func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// DecodeConsoleText 转换系统命令的输出，它们使用控制台代码页，在中文系统上是 GBK。
func DecodeConsoleText(output []byte) string {
	if len(output) == 0 {
		return ""
	}
	const oemCodePage = 1
	length, err := windows.MultiByteToWideChar(oemCodePage, 0, &output[0], int32(len(output)), nil, 0)
	if err != nil {
		return string(output)
	}
	decoded := make([]uint16, length)
	if _, err := windows.MultiByteToWideChar(oemCodePage, 0, &output[0], int32(len(output)), &decoded[0], length); err != nil {
		return string(output)
	}
	return windows.UTF16ToString(decoded)
}
