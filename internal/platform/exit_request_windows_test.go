package platform

import (
	"os"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ownControlWindow 只找本进程的窗口：正在运行的程序也有同名窗口，向它发送消息会让它退出。
func ownControlWindow(test *testing.T) uintptr {
	test.Helper()
	name, err := windows.UTF16PtrFromString(controlWindowName)
	if err != nil {
		test.Fatal(err)
	}
	findWindow, windowOwner := user32.NewProc("FindWindowExW"), user32.NewProc("GetWindowThreadProcessId")
	var window uintptr
	for {
		window, _, _ = findWindow.Call(0, window, uintptr(unsafe.Pointer(name)), 0)
		if window == 0 {
			test.Fatal("the control window was not found")
		}
		var owner uint32
		_, _, _ = windowOwner.Call(window, uintptr(unsafe.Pointer(&owner)))
		if int(owner) == os.Getpid() {
			return window
		}
	}
}

func TestExitRequestsWaitForTheCleanup(test *testing.T) {
	if IsSessionEnding() {
		test.Error("the session is not ending while the tests are running")
	}
	var finished atomic.Int32
	var wasSessionEnding atomic.Bool
	if err := WatchExitRequests(func(isSessionEnding bool) {
		time.Sleep(100 * time.Millisecond)
		wasSessionEnding.Store(isSessionEnding)
		finished.Add(1)
	}); err != nil {
		test.Fatal(err)
	}
	window := ownControlWindow(test)
	if answer, _, _ := sendMessage.Call(window, messageQueryEndSession, 0, 0); answer != 1 {
		test.Errorf("the window must allow the session to end, got %d", answer)
	}
	_, _, _ = sendMessage.Call(window, messageEndSession, 0, 0)
	if finished.Load() != 0 {
		test.Error("a cancelled shutdown must not trigger the cleanup")
	}
	_, _, _ = sendMessage.Call(window, messageEndSession, 1, 0)
	if finished.Load() != 1 || !wasSessionEnding.Load() {
		test.Errorf("the message must return only after the cleanup, finished %d times", finished.Load())
	}
	_, _, _ = sendMessage.Call(window, messageClose, 0, 0)
	if finished.Load() != 2 || wasSessionEnding.Load() || ownControlWindow(test) != window {
		test.Errorf("a request to close must trigger the cleanup and keep the window, finished %d times", finished.Load())
	}

	new(trayWindow).handle(0, messageClose, 0, 0)
	for deadline := time.Now().Add(5 * time.Second); finished.Load() < 3 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
	}
	if finished.Load() != 3 {
		test.Error("a request that only reaches the tray window must end the program too")
	}
}
