package platform

import "golang.org/x/sys/windows"

// notifyIconData 的布局与 shellapi.h 的 NOTIFYICONDATAW 一致。
type notifyIconData struct {
	size            uint32
	window          uintptr
	identifier      uint32
	fields          uint32
	callbackMessage uint32
	image           uintptr
	tooltip         [128]uint16
	state           [2]uint32
	balloonText     [256]uint16
	version         uint32
	balloonTitle    [64]uint16
	balloonFlags    uint32
	unique          windows.GUID
	balloonImage    uintptr
}

// setText 截断放不下的内容，最后一位必须留给结尾的零。
func setText(field []uint16, text string) {
	encoded, err := windows.UTF16FromString(text)
	if err != nil {
		return
	}
	copy(field[:len(field)-1], encoded)
}
