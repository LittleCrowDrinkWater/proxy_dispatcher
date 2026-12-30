package platform

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	trayWindowName = "proxy_dispatcher_tray"

	messageCreate      = 0x0001
	messageContextMenu = 0x007B
	messageTimer       = 0x0113
	messageTray        = 0x8001
	messageHide        = 0x8002
	messageNotify      = 0x8004
	traySelect         = 0x0400
	trayKeySelect      = 0x0401
	trayBalloonClick   = 0x0405

	notifyAdd        = 0
	notifyModify     = 1
	notifyDelete     = 2
	notifySetVersion = 4
	notifyVersion    = 4
	// 依次表示消息、图标和提示文字有效，以及使用系统自带的提示样式
	notifyFields = 0x01 | 0x02 | 0x04 | 0x80
	notifyInfo   = 0x10
	// 通知使用警告图标
	balloonWarning = 0x02

	smallIconWidth    = 49
	iconFormatVersion = 0x00030000

	trayRetryMilliseconds = 5000
	repeatedClickLimit    = time.Second
)

var (
	shell32               = windows.NewLazySystemDLL("shell32.dll")
	notifyIcon            = shell32.NewProc("Shell_NotifyIconW")
	registerWindowMessage = user32.NewProc("RegisterWindowMessageW")
	setTimer              = user32.NewProc("SetTimer")
	killTimer             = user32.NewProc("KillTimer")
	findWindow            = user32.NewProc("FindWindowW")
	dpiForWindow          = user32.NewProc("GetDpiForWindow")
	dpiForSystem          = user32.NewProc("GetDpiForSystem")
	systemMetricsForDpi   = user32.NewProc("GetSystemMetricsForDpi")
	createIcon            = user32.NewProc("CreateIconFromResourceEx")
	destroyIcon           = user32.NewProc("DestroyIcon")
)

type trayWindow struct {
	icon           TrayIcon
	window         uintptr
	image          uintptr
	taskbarCreated uintptr
	lastClick      time.Time
	hidden         *hiddenWindow
	// notifying 保证一次只发送一条通知
	notifying sync.Mutex
	// title 和 text 是正在发送的通知
	title, text string
}

// Show 显示图标。一个进程同时只能显示一个，移除之后可以再次显示。
func (icon TrayIcon) Show() (ShownIcon, error) {
	name, err := windows.UTF16PtrFromString("TaskbarCreated")
	if err != nil {
		return nil, err
	}
	shown := &trayWindow{icon: icon}
	shown.taskbarCreated, _, _ = registerWindowMessage.Call(uintptr(unsafe.Pointer(name)))
	if shown.hidden, err = openHiddenWindow(trayWindowName, shown.handle); err != nil {
		return nil, err
	}
	return shown, nil
}

func (shown *trayWindow) Remove() {
	_, _, _ = sendMessage.Call(shown.hidden.handle, messageHide, 0, 0)
	shown.hidden.close()
}

func (shown *trayWindow) Notify(title, text string) {
	shown.notifying.Lock()
	defer shown.notifying.Unlock()
	shown.title, shown.text = title, text
	// 图标的内容只能由窗口所在的线程使用，所以由它来弹出通知。这个调用等它处理完才返回
	_, _, _ = sendMessage.Call(shown.hidden.handle, messageNotify, 0, 0)
}

func (shown *trayWindow) handle(window, message, _, second uintptr) (uintptr, bool) {
	switch message {
	case messageCreate:
		// 打开网址时系统可能会用到 COM
		_ = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
		shown.window = window
		shown.add()
		return 0, true
	case shown.taskbarCreated, messageTimer:
		shown.add()
		return 0, true
	case messageHide:
		_, _, _ = killTimer.Call(shown.window, 1)
		shown.notify(notifyDelete)
		return 0, true
	case messageNotify:
		data := shown.describeNotification()
		_, _, _ = notifyIcon.Call(notifyModify, uintptr(unsafe.Pointer(&data)))
		return 0, true
	case messageTray:
		switch second & 0xFFFF {
		case traySelect, trayKeySelect, messageContextMenu, trayBalloonClick:
			shown.click()
		}
		return 0, true
	case messageClose:
		forwardExitRequest()
		return 0, true
	}
	return 0, false
}

// add 显示图标。登录后不久任务栏可能还没有创建或者来不及应答，这时稍后再试。
// 任务栏重建和屏幕缩放改变之后也要重新执行，重复执行没有影响。
func (shown *trayWindow) add() {
	previous := shown.image
	shown.image = loadTrayImage(shown.icon.Images)
	shown.notify(notifyDelete)
	if shown.notify(notifyAdd) {
		_, _, _ = killTimer.Call(shown.window, 1)
		shown.notify(notifySetVersion)
	} else {
		_, _, _ = setTimer.Call(shown.window, 1, trayRetryMilliseconds, 0)
	}
	if previous != 0 {
		_, _, _ = destroyIcon.Call(previous)
	}
}

func (shown *trayWindow) click() {
	if time.Since(shown.lastClick) < repeatedClickLimit {
		return
	}
	shown.lastClick = time.Now()
	shown.icon.OnClick()
}

func (shown *trayWindow) notify(action uintptr) bool {
	data := shown.describe()
	result, _, _ := notifyIcon.Call(action, uintptr(unsafe.Pointer(&data)))
	return result != 0
}

func (shown *trayWindow) describe() notifyIconData {
	data := notifyIconData{window: shown.window, identifier: 1, fields: notifyFields, callbackMessage: messageTray, image: shown.image, version: notifyVersion}
	data.size = uint32(unsafe.Sizeof(data))
	setText(data.tooltip[:], shown.icon.Tooltip)
	return data
}

func (shown *trayWindow) describeNotification() notifyIconData {
	data := shown.describe()
	data.fields |= notifyInfo
	data.balloonFlags = balloonWarning
	setText(data.balloonTitle[:], shown.title)
	setText(data.balloonText[:], shown.text)
	return data
}

// loadTrayImage 按任务栏所在屏幕的缩放加载图像，否则在高分屏上会模糊。失败时返回零，图标显示为空白。
func loadTrayImage(file []byte) uintptr {
	dpi, _, _ := dpiForSystem.Call()
	if name, err := windows.UTF16PtrFromString("Shell_TrayWnd"); err == nil {
		if taskbar, _, _ := findWindow.Call(uintptr(unsafe.Pointer(name)), 0); taskbar != 0 {
			dpi, _, _ = dpiForWindow.Call(taskbar)
		}
	}
	size, _, _ := systemMetricsForDpi.Call(smallIconWidth, dpi)
	image, err := pickIconImage(file, int(size))
	if err != nil {
		return 0
	}
	handle, _, _ := createIcon.Call(uintptr(unsafe.Pointer(&image[0])), uintptr(len(image)), 1, iconFormatVersion, size, size, 0)
	return handle
}

// pickIconImage 从 ico 文件中选出不小于 size 的最小图像，都不够大时选最大的。
func pickIconImage(file []byte, size int) ([]byte, error) {
	const headerSize, entrySize = 6, 16
	if len(file) < headerSize {
		return nil, errors.New("icon file is incomplete")
	}
	var picked []byte
	pickedWidth := 0
	for i := range int(binary.LittleEndian.Uint16(file[4:])) {
		if len(file) < headerSize+(i+1)*entrySize {
			return nil, errors.New("icon file is incomplete")
		}
		entry := file[headerSize+i*entrySize:]
		width := int(entry[0])
		length, offset := int(binary.LittleEndian.Uint32(entry[8:])), int(binary.LittleEndian.Uint32(entry[12:]))
		if length == 0 || offset+length > len(file) {
			return nil, errors.New("icon file is incomplete")
		}
		isBetter := pickedWidth < size && width > pickedWidth || width >= size && width < pickedWidth
		if isBetter {
			picked, pickedWidth = file[offset:offset+length], width
		}
	}
	if picked == nil {
		return nil, errors.New("icon file has no images")
	}
	return picked, nil
}

// OpenAddress 用默认浏览器打开网址。
func OpenAddress(address string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("open %s: %w", address, err)
	}
	return nil
}
