package autostart

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// newTestEntry 使用单独的位置，不能碰到真正的开机启动设置。
func newTestEntry(test *testing.T) Entry {
	test.Helper()
	root := fmt.Sprintf(`Software\proxy_dispatcher_test_%d`, os.Getpid())
	entry := newEntry(root)
	test.Cleanup(func() {
		for _, path := range []string{entry.commands, entry.approvals, root + `\Explorer\StartupApproved`, root + `\Explorer`, root} {
			_ = registry.DeleteKey(registry.CURRENT_USER, path)
		}
	})
	return entry
}

func expectArguments(test *testing.T, entry Entry, expected []string) {
	test.Helper()
	if arguments, err := entry.Arguments(); err != nil || !slices.Equal(arguments, expected) {
		test.Errorf("expected %q, got %q, error %v", expected, arguments, err)
	}
}

func TestEntryIsSavedAndRemoved(test *testing.T) {
	entry := newTestEntry(test)
	expectArguments(test, entry, nil)
	if err := entry.Remove(); err != nil {
		test.Errorf("removing a missing entry must succeed: %v", err)
	}
	arguments := []string{`C:\two words\proxy_dispatcher.exe`, "start", "-quiet", "-config", `D:\other folder\config.yaml`}
	if err := entry.Set([]string{`C:\former.exe`}); err != nil {
		test.Fatal(err)
	}
	if err := entry.Set(arguments); err != nil {
		test.Fatal(err)
	}
	expectArguments(test, entry, arguments)
	if err := entry.Remove(); err != nil {
		test.Fatal(err)
	}
	expectArguments(test, entry, nil)
}

func TestEntryTurnedOffInTaskManager(test *testing.T) {
	entry := newTestEntry(test)
	arguments := []string{`C:\proxy_dispatcher.exe`, "start"}
	if err := entry.Set(arguments); err != nil {
		test.Fatal(err)
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, entry.approvals, registry.SET_VALUE)
	if err != nil {
		test.Fatal(err)
	}
	defer key.Close()
	for approval, expected := range map[byte][]string{2: arguments, 3: nil, 6: arguments, 7: nil} {
		if err := key.SetBinaryValue(entry.name, []byte{approval, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8}); err != nil {
			test.Fatal(err)
		}
		expectArguments(test, entry, expected)
	}
	if err := key.SetBinaryValue(entry.name, []byte{3, 0, 0, 0}); err != nil {
		test.Fatal(err)
	}
	if err := entry.Set(arguments); err != nil {
		test.Fatal(err)
	}
	expectArguments(test, entry, arguments)
}

func TestRealEntryIsTheOneWindowsReads(test *testing.T) {
	expected := Entry{
		name:      "proxy_dispatcher",
		commands:  `Software\Microsoft\Windows\CurrentVersion\Run`,
		approvals: `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`,
	}
	if entry := New(); entry != expected {
		test.Errorf("unexpected location: %+v", entry)
	}
}
