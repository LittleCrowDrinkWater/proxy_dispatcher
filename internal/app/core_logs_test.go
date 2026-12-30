package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecentCoreLogsAreKept(test *testing.T) {
	path := filepath.Join(test.TempDir(), "core.log")
	directory := filepath.Join(filepath.Dir(path), LogDirectory)
	if err := archiveCoreLog(path, directory); err != nil {
		test.Fatalf("the first start has no log yet: %v", err)
	}
	start := time.Date(2026, 1, 1, 8, 0, 0, 0, time.Local)
	for i := range coreLogLimit + 2 {
		if err := os.WriteFile(path, []byte{byte('a' + i)}, 0o600); err != nil {
			test.Fatal(err)
		}
		if err := os.Chtimes(path, start, start.Add(time.Duration(i)*time.Hour)); err != nil {
			test.Fatal(err)
		}
		if err := archiveCoreLog(path, directory); err != nil {
			test.Fatal(err)
		}
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		test.Fatal(err)
	}
	if err := archiveCoreLog(path, directory); err != nil {
		test.Fatal(err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != coreLogLimit || entries[0].Name() != "core_20260101_100000.log" {
		test.Fatalf("unexpected files %v, %v", entries, err)
	}
	if content, err := os.ReadFile(filepath.Join(directory, "core_20260101_140000.log")); err != nil || string(content) != "g" {
		test.Errorf("unexpected content %q, %v", content, err)
	}
}
