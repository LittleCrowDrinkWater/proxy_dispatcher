package app

import (
	"path/filepath"
	"strings"
	"testing"

	"proxy_dispatcher/internal/settings"
)

// 双击启动时用户只能看到这一句原因，要说清楚缺什么、放在哪里。
func TestMissingCoreIsReportedFirst(test *testing.T) {
	directory := test.TempDir()
	dispatcher := newTestDispatcher(test, &settings.Settings{
		DataDir: filepath.Join(directory, "data"), ProbeSlots: 1, ChinaDirect: true,
		Core:     settings.CoreSettings{Path: filepath.Join(directory, "mihomo.exe")},
		Services: []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}}},
	})
	if err := dispatcher.prepare(test.Context()); err == nil || !strings.Contains(err.Error(), "mihomo is missing") {
		test.Errorf("unexpected error %v", err)
	}
}
