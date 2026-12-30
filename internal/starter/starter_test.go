package starter

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/web"
)

const (
	simulatedProgram = "simulated_program"
	simulatedFailure = "simulated_failure"
	lifetime         = 30 * time.Second
)

// TestMain 让测试程序在带有特定参数时扮演主程序。
func TestMain(tests *testing.M) {
	if len(os.Args) == 3 {
		switch os.Args[1] {
		case simulatedProgram:
			runSimulatedProgram(os.Args[2])
		case simulatedFailure:
			fmt.Fprintln(os.Stderr, "error:", os.Args[2])
			os.Exit(1)
		}
	}
	os.Exit(tests.Run())
}

func runSimulatedProgram(dataDir string) {
	time.AfterFunc(lifetime, func() { os.Exit(0) })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	startedAt := time.Now()
	if err == nil {
		err = web.RecordPage(dataDir, "http://"+listener.Addr().String(), startedAt)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = http.Serve(listener, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/exit" {
			os.Exit(0)
		}
		_ = json.NewEncoder(writer).Encode(status.Snapshot{StartedAt: startedAt})
	}))
}

type openedPages struct{ addresses []string }

func (pages *openedPages) open(address string) error {
	pages.addresses = append(pages.addresses, address)
	return nil
}

func TestProgramIsStartedOnceAndItsPageOpened(test *testing.T) {
	test.Parallel()
	dataDir, pages := test.TempDir(), &openedPages{}
	test.Cleanup(func() {
		if len(pages.addresses) > 0 {
			_, _ = http.Get(pages.addresses[0] + "/exit")
		}
	})
	// 第二次用另一个目录，多启动了一份的话会在那里留下记录
	unused := test.TempDir()
	for _, directory := range []string{dataDir, unused} {
		started := Starter{Arguments: []string{simulatedProgram, directory}, DataDir: dataDir, Open: pages.open}
		if err := started.Start(test.Context()); err != nil {
			test.Fatal(err)
		}
	}
	time.Sleep(time.Second)
	if entries, err := os.ReadDir(unused); err != nil || len(entries) > 0 {
		test.Errorf("a second copy was started, error %v", err)
	}
	if len(pages.addresses) != 2 || pages.addresses[0] != pages.addresses[1] {
		test.Errorf("the second start must open the page of the first, got %q", pages.addresses)
	}
}

func TestFailureShowsTheReason(test *testing.T) {
	test.Parallel()
	pages := &openedPages{}
	started := Starter{Arguments: []string{simulatedFailure, "the port is wrong"}, DataDir: test.TempDir(), Open: pages.open}
	if err := started.Start(test.Context()); err == nil || err.Error() != "the port is wrong" || len(pages.addresses) != 0 {
		test.Errorf("unexpected error %v, opened %q", err, pages.addresses)
	}
	if described := describeExit(errors.New("exit status 2"), "\n"); !strings.Contains(described.Error(), "exit status 2") {
		test.Errorf("an exit without a reason must still be described, got %v", described)
	}
}

// 连续双击两次时，后启动的那份因为数据目录被占用而退出，这不是失败。
func TestSecondStartWaitsForTheFirst(test *testing.T) {
	test.Parallel()
	dataDir, pages := test.TempDir(), &openedPages{}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	startedAt := time.Now()
	server := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(writer).Encode(status.Snapshot{StartedAt: startedAt})
	})}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	time.AfterFunc(time.Second, func() { _ = web.RecordPage(dataDir, "http://"+listener.Addr().String(), startedAt) })
	started := Starter{Arguments: []string{simulatedFailure, "another instance"}, DataDir: dataDir, Open: pages.open}
	if err := started.Start(test.Context()); err != nil || len(pages.addresses) != 1 {
		test.Errorf("unexpected error %v, opened %q", err, pages.addresses)
	}
}

func TestQuietStartDoesNotWait(test *testing.T) {
	test.Parallel()
	dataDir := test.TempDir()
	if err := (Starter{Arguments: []string{simulatedProgram, dataDir}, DataDir: dataDir}).StartQuietly(); err != nil {
		test.Fatal(err)
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if address, isRunning := web.FindPage(test.Context(), dataDir); isRunning {
			_, _ = http.Get(address + "/exit")
			return
		}
	}
	test.Error("the program did not start")
}
