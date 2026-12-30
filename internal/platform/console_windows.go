package platform

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var consoleProcesses = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList")

// OwnsConsole 判断控制台窗口是不是专门为本进程打开的，例如在资源管理器里双击。这样的窗口在进程退出时马上关闭，来不及看上面的内容。
func OwnsConsole() bool {
	var processes [2]uint32
	count, _, _ := consoleProcesses.Call(uintptr(unsafe.Pointer(&processes[0])), uintptr(len(processes)))
	return count == 1
}
