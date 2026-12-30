package activity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogFileKeepsOnePreviousPart(test *testing.T) {
	path := filepath.Join(test.TempDir(), "logs", "dispatcher.log")
	previous := filepath.Join(filepath.Dir(path), "dispatcher_previous.log")
	expect := func(path, expected string) {
		test.Helper()
		if content, err := os.ReadFile(path); err != nil || string(content) != expected {
			test.Errorf("%s contains %q, %v", filepath.Base(path), content, err)
		}
	}
	write := func(logFile *LogFile, content string) {
		test.Helper()
		if written, err := logFile.Write([]byte(content)); written != len(content) || err != nil {
			test.Errorf("wrote %d bytes, %v", written, err)
		}
	}
	first, err := OpenLogFile(path, 10)
	if err != nil {
		test.Fatal(err)
	}
	write(first, "first\n")
	if err := first.Close(); err != nil {
		test.Fatal(err)
	}
	write(first, "lost\n")

	second, err := OpenLogFile(path, 10)
	if err != nil {
		test.Fatal(err)
	}
	defer second.Close()
	write(second, "2nd\n")
	expect(path, "first\n2nd\n")
	write(second, "third\n")
	expect(previous, "first\n2nd\n")
	expect(path, "third\n")
	write(second, strings.Repeat("x", 20))
	write(second, "last\n")
	expect(previous, strings.Repeat("x", 20))
	expect(path, "last\n")

	if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 2 {
		test.Errorf("unexpected files %v, %v", entries, err)
	}
}

func TestLogFileContinuesWhenItCannotBeRenamed(test *testing.T) {
	path := filepath.Join(test.TempDir(), "dispatcher.log")
	logFile, err := OpenLogFile(path, 10)
	if err != nil {
		test.Fatal(err)
	}
	defer logFile.Close()
	// 改名的目标是一个非空目录时必定失败
	if err := os.MkdirAll(filepath.Join(filepath.Dir(path), "dispatcher_previous.log", "x"), 0o700); err != nil {
		test.Fatal(err)
	}
	for range 3 {
		_, _ = logFile.Write([]byte("one line\n"))
	}
	if content, err := os.ReadFile(path); err != nil || len(content) != 27 {
		test.Errorf("lines were lost: %q, %v", content, err)
	}
}
