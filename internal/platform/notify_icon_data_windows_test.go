package platform

import (
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestNotificationsFitTheSystemStructure(test *testing.T) {
	// 64 位系统上 NOTIFYICONDATAW 的大小，对不上时系统会拒绝
	if size := unsafe.Sizeof(notifyIconData{}); unsafe.Sizeof(uintptr(0)) == 8 && size != 976 {
		test.Errorf("unexpected size %d", size)
	}
	shown := &trayWindow{icon: TrayIcon{Tooltip: "tooltip"}, title: "标题", text: strings.Repeat("长", 300)}
	data := shown.describe()
	if data.fields&notifyInfo != 0 || data.balloonText[0] != 0 {
		test.Error("showing the icon again must not repeat the notification")
	}
	data = shown.describeNotification()
	if data.fields&notifyInfo == 0 || windows.UTF16ToString(data.balloonTitle[:]) != "标题" || windows.UTF16ToString(data.balloonText[:]) != strings.Repeat("长", 255) {
		test.Errorf("unexpected notification %q %q", windows.UTF16ToString(data.balloonTitle[:]), windows.UTF16ToString(data.balloonText[:]))
	}
	if windows.UTF16ToString(data.tooltip[:]) != "tooltip" {
		test.Error("the tooltip is lost")
	}
}
