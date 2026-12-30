package systemproxy

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// 只读取，不写入：写入会影响这台电脑正在使用的代理。
func TestReadingAgreesWithTheRegistry(test *testing.T) {
	settings, err := systemAccess{}.Read()
	if err != nil {
		test.Fatal(err)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		test.Fatal(err)
	}
	defer key.Close()
	isEnabled, _, _ := key.GetIntegerValue("ProxyEnable")
	server, _, _ := key.GetStringValue("ProxyServer")
	if (settings.activeServer() != "") != (isEnabled != 0 && server != "") || (isEnabled != 0 && settings.Server != server) {
		test.Errorf("the settings do not match the registry: flags %d, enabled %d", settings.Flags, isEnabled)
	}
}
