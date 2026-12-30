package app

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func newProgramDispatcher(test *testing.T, configPath string, entry autostartEntry) *Dispatcher {
	test.Helper()
	dispatcher := NewDispatcher(&settings.Settings{ConfigPath: configPath, DataDir: test.TempDir()}, slog.New(slog.DiscardHandler))
	dispatcher.autostart = entry
	return dispatcher
}

func expectAutostart(test *testing.T, dispatcher *Dispatcher, expected status.Autostart) {
	test.Helper()
	if described, err := dispatcher.Program(); err != nil || described.Autostart != expected || described.Version == "" {
		test.Errorf("expected %+v, got %+v, error %v", expected, described, err)
	}
}

func TestAutostartFollowsTheSwitch(test *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		test.Fatal(err)
	}
	beside, elsewhere := filepath.Join(filepath.Dir(executable), "config.yaml"), filepath.Join(test.TempDir(), "config.yaml")
	cases := map[string]struct {
		configPath string
		expected   []string
	}{
		"no config file":         {"", []string{executable, "start", "-quiet"}},
		"config next to program": {strings.ToUpper(beside), []string{executable, "start", "-quiet"}},
		"config in other folder": {elsewhere, []string{executable, "start", "-quiet", "-config", elsewhere}},
	}
	for name, testCase := range cases {
		entry := &memoryAutostart{}
		dispatcher := newProgramDispatcher(test, testCase.configPath, entry)
		expectAutostart(test, dispatcher, status.Autostart{State: status.AutostartOff})
		if err := dispatcher.SetAutostart(true); err != nil {
			test.Fatal(err)
		}
		if !slices.Equal(entry.arguments, testCase.expected) {
			test.Errorf("%s: unexpected arguments %q", name, entry.arguments)
		}
		expectAutostart(test, dispatcher, status.Autostart{State: status.AutostartOn})
		if err := dispatcher.SetAutostart(false); err != nil {
			test.Fatal(err)
		}
		expectAutostart(test, dispatcher, status.Autostart{State: status.AutostartOff})
	}
}

func TestAutostartOfAnotherCopyIsNotMistakenForThisOne(test *testing.T) {
	entry := &memoryAutostart{arguments: []string{`C:\former\proxy_dispatcher.exe`, "start", "-quiet"}}
	dispatcher := newProgramDispatcher(test, "", entry)
	expectAutostart(test, dispatcher, status.Autostart{State: status.AutostartOther, Program: entry.arguments[0]})
	if err := dispatcher.SetAutostart(true); err != nil {
		test.Fatal(err)
	}
	expectAutostart(test, dispatcher, status.Autostart{State: status.AutostartOn})
	// 同一份程序换了配置文件也不算
	dispatcher.settings.ConfigPath = filepath.Join(test.TempDir(), "config.yaml")
	expectAutostart(test, dispatcher, status.Autostart{State: status.AutostartOther, Program: entry.arguments[0]})
}

func TestAutostartFailuresAreReported(test *testing.T) {
	dispatcher := newProgramDispatcher(test, "", &memoryAutostart{err: errors.ErrUnsupported})
	expectAutostart(test, dispatcher, status.Autostart{State: status.AutostartUnsupported})
	dispatcher.autostart = &memoryAutostart{err: errors.New("access denied")}
	if _, err := dispatcher.Program(); err == nil {
		test.Error("a failed read must not look like a switch that is off")
	}
	if err := dispatcher.SetAutostart(true); err == nil {
		test.Error("a failed change must be reported")
	}
}
