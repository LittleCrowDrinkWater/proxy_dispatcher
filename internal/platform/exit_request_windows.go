package platform

import (
	"sync/atomic"

	"golang.org/x/sys/windows"
)

const (
	controlWindowName = "proxy_dispatcher_control"

	messageClose           = 0x0010
	messageQueryEndSession = 0x0011
	messageEndSession      = 0x0016

	// 默认是 0x280，数值大的先收到关机通知。收尾时需要其他代理客户端仍在运行
	earlyShutdownLevel = 0x3FF

	metricShuttingDown = 0x2000
)

var (
	setShutdownParameters = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetProcessShutdownParameters")
	postMessage           = user32.NewProc("PostMessageW")
	systemMetrics         = user32.NewProc("GetSystemMetrics")

	controlWindow atomic.Uintptr
)

// WatchExitRequests 在注销、关机，或者其他程序请求退出（例如不带 /F 的 taskkill）时调用 onExit。
// 注销和关机时 isSessionEnding 为真，系统等 onExit 返回之后才结束本进程，但最多只等几秒。
//
// 只处理控制台事件是不够的：进程加载 user32 之后不再收到注销和关机事件，而读写系统代理就会加载它。
func WatchExitRequests(onExit func(isSessionEnding bool)) error {
	_, _, _ = setShutdownParameters.Call(earlyShutdownLevel, 0)
	window, err := openHiddenWindow(controlWindowName, func(_, message, first, _ uintptr) (uintptr, bool) {
		switch message {
		case messageQueryEndSession:
			return 1, true
		case messageEndSession:
			// 其他程序可能取消关机，此时 first 为零
			if first != 0 {
				onExit(true)
			}
			return 0, true
		case messageClose:
			// 默认处理会销毁窗口，之后就收不到关机通知了
			onExit(false)
			return 0, true
		}
		return 0, false
	})
	if err != nil {
		return err
	}
	controlWindow.Store(window.handle)
	return nil
}

// IsSessionEnding 判断系统是否正在注销或关机，关机被取消后恢复为假。
func IsSessionEnding() bool {
	result, _, _ := systemMetrics.Call(metricShuttingDown)
	return result != 0
}

// forwardExitRequest 供本进程的其他窗口使用：不带 /F 的 taskkill 只通知它找到的第一个窗口，不一定是负责退出的那个。
func forwardExitRequest() {
	if window := controlWindow.Load(); window != 0 {
		_, _, _ = postMessage.Call(window, messageClose, 0, 0)
	}
}
