package platform

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	registerClass          = user32.NewProc("RegisterClassExW")
	createWindow           = user32.NewProc("CreateWindowExW")
	getMessage             = user32.NewProc("GetMessageW")
	dispatchMessage        = user32.NewProc("DispatchMessageW")
	defaultWindowProcedure = user32.NewProc("DefWindowProcW")
	destroyWindow          = user32.NewProc("DestroyWindow")
	postQuitMessage        = user32.NewProc("PostQuitMessage")
	unregisterClass        = user32.NewProc("UnregisterClassW")
	sendMessage            = user32.NewProc("SendMessageW")
)

const messageShut = 0x8003

// hiddenWindow 是在单独的线程上处理消息的隐藏窗口。
type hiddenWindow struct {
	handle   uintptr
	finished chan struct{}
}

type windowClass struct {
	size, style                        uint32
	procedure                          uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	smallIcon                          uintptr
}

type windowMessage struct {
	window         uintptr
	identifier     uint32
	first, second  uintptr
	time           uint32
	x, y           int32
	privateDetails uint32
}

// openHiddenWindow 创建一个隐藏窗口，并在单独的线程上一直处理它的消息。同一个名称要等前一个关闭之后才能再用。
// handle 返回假表示交给系统默认处理。
//
// 窗口必须是普通的隐藏窗口，只收消息的特殊窗口收不到关机和任务栏重建的通知。
func openHiddenWindow(name string, handle func(window, message, first, second uintptr) (uintptr, bool)) (*hiddenWindow, error) {
	opened := &hiddenWindow{finished: make(chan struct{})}
	created := make(chan error)
	go func() {
		defer close(opened.finished)
		// 窗口的消息只会送到创建它的线程
		runtime.LockOSThread()
		window, instance, err := createHiddenWindow(name, handle)
		opened.handle = window
		created <- err
		if err != nil {
			return
		}
		var message windowMessage
		for {
			result, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
			if int32(result) <= 0 {
				if encodedName, err := windows.UTF16PtrFromString(name); err == nil {
					_, _, _ = unregisterClass.Call(uintptr(unsafe.Pointer(encodedName)), uintptr(instance))
				}
				return
			}
			_, _, _ = dispatchMessage.Call(uintptr(unsafe.Pointer(&message)))
		}
	}()
	if err := <-created; err != nil {
		return nil, err
	}
	return opened, nil
}

// close 关闭窗口，返回之后可以用同一个名称再创建一个。不能在处理消息的函数里调用。
func (opened *hiddenWindow) close() {
	_, _, _ = sendMessage.Call(opened.handle, messageShut, 0, 0)
	<-opened.finished
}

func createHiddenWindow(name string, handle func(window, message, first, second uintptr) (uintptr, bool)) (uintptr, windows.Handle, error) {
	encodedName, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, 0, err
	}
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &instance); err != nil {
		return 0, 0, fmt.Errorf("GetModuleHandleEx: %w", err)
	}
	class := windowClass{instance: uintptr(instance), className: encodedName, procedure: windows.NewCallback(func(window, message, first, second uintptr) uintptr {
		if message == messageShut {
			// 只有创建窗口的线程可以销毁它
			_, _, _ = destroyWindow.Call(window)
			_, _, _ = postQuitMessage.Call(0)
			return 0
		}
		if result, isHandled := handle(window, message, first, second); isHandled {
			return result
		}
		result, _, _ := defaultWindowProcedure.Call(window, message, first, second)
		return result
	})}
	class.size = uint32(unsafe.Sizeof(class))
	if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return 0, 0, fmt.Errorf("RegisterClassEx: %w", err)
	}
	window, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(encodedName)), uintptr(unsafe.Pointer(encodedName)), 0, 0, 0, 0, 0, 0, 0, uintptr(instance), 0)
	if window == 0 {
		_, _, _ = unregisterClass.Call(uintptr(unsafe.Pointer(encodedName)), uintptr(instance))
		return 0, 0, fmt.Errorf("CreateWindowEx: %w", err)
	}
	return window, instance, nil
}
