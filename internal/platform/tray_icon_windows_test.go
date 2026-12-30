package platform

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func readTrayImages(test *testing.T) []byte {
	test.Helper()
	images, err := os.ReadFile(filepath.Join("..", "app", "tray_icon.ico"))
	if err != nil {
		test.Fatal(err)
	}
	return images
}

func TestIconImageFitsTheScreenScale(test *testing.T) {
	images := readTrayImages(test)
	for size, expected := range map[int]int{16: 16, 17: 20, 32: 32, 48: 48, 300: 64} {
		image, err := pickIconImage(images, size)
		if err != nil {
			test.Fatal(err)
		}
		// PNG 文件的第 20 个字节是宽度的最低位
		if width := int(image[19]); width != expected {
			test.Errorf("size %d: expected an image of width %d, got %d", size, expected, width)
		}
	}
	for _, length := range []int{0, 5, 20, len(images) - 1} {
		if _, err := pickIconImage(images[:length], 32); err == nil {
			test.Errorf("a file cut to %d bytes must be refused", length)
		}
	}
	handle := loadTrayImage(images)
	if handle == 0 {
		test.Fatal("the system does not accept the image")
	}
	_, _, _ = destroyIcon.Call(handle)
}

func TestTrayClicksOpenThePageOnce(test *testing.T) {
	clicks := 0
	shown := &trayWindow{icon: TrayIcon{OnClick: func() { clicks++ }}}
	for _, event := range []uintptr{0x0200, 0x0201, 0x0202, traySelect, traySelect} {
		shown.handle(0, messageTray, 0, event|1<<16)
	}
	if clicks != 1 {
		test.Errorf("a double click must open the page once, got %d", clicks)
	}
	for _, event := range []uintptr{trayKeySelect, messageContextMenu} {
		shown.lastClick = time.Time{}
		shown.handle(0, messageTray, 0, event)
	}
	if clicks != 3 {
		test.Errorf("the keyboard and the right button must work too, got %d", clicks)
	}
}

// 编号重复时这里编译不过。重复的编号会让窗口把一个消息当成另一个，例如发通知时关掉图标。
var _ = map[uintptr]string{
	messageCreate: "create", messageClose: "close", messageContextMenu: "context menu", messageTimer: "timer",
	messageTray: "tray", messageHide: "hide", messageShut: "shut", messageNotify: "notify",
}
