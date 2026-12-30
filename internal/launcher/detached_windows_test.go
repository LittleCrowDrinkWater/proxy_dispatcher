package launcher

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
)

const (
	simulatedProgram = "simulated_program"
	simulatedClient  = "simulated_client"
	lifetime         = 30 * time.Second
)

type clientReport struct {
	ProcessID int
	ParentID  int
	Directory string
	Arguments []string
}

// TestMain 让测试程序在带有特定参数时扮演中间进程、主程序或者客户端。
func TestMain(tests *testing.M) {
	role, arguments := "", []string(nil)
	if len(os.Args) > 2 {
		role, arguments = os.Args[1], os.Args[2:]
	}
	var err error
	switch role {
	case Subcommand:
		err = RunSubcommand(arguments)
	case simulatedProgram:
		port, _ := strconv.Atoi(arguments[1])
		if _, err = newRealLauncher(arguments[0], port).Ensure(); err == nil {
			time.Sleep(lifetime)
		}
	case simulatedClient:
		runSimulatedClient(arguments[0])
	default:
		os.Exit(tests.Run())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runSimulatedClient(port string) {
	time.AfterFunc(lifetime, func() { os.Exit(0) })
	directory, _ := os.Getwd()
	report := clientReport{ProcessID: os.Getpid(), ParentID: os.Getppid(), Directory: directory, Arguments: os.Args[1:]}
	_ = http.ListenAndServe(net.JoinHostPort("127.0.0.1", port), http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/exit" {
			os.Exit(0)
		}
		_ = json.NewEncoder(writer).Encode(report)
	}))
}

func newRealLauncher(command string, port int) *Launcher {
	return New(settings.LaunchSettings{Command: command, Arguments: []string{simulatedClient, strconv.Itoa(port), `two words "quoted"`}}, port)
}

// prepareClient 复制一份测试程序当作客户端，否则测试程序自己会被认成正在运行的客户端。
func prepareClient(test *testing.T) (string, int) {
	test.Helper()
	original, err := os.Open(os.Args[0])
	if err != nil {
		test.Fatal(err)
	}
	defer original.Close()
	command := filepath.Join(test.TempDir(), "simulated client.exe")
	copied, err := os.Create(command)
	if err != nil {
		test.Fatal(err)
	}
	if _, err := io.Copy(copied, original); err != nil {
		test.Fatal(err)
	}
	if err := copied.Close(); err != nil {
		test.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	test.Cleanup(func() {
		if report, isRunning := askClient(port); isRunning {
			_, _ = http.Get(fmt.Sprintf("http://127.0.0.1:%d/exit", port))
			platform.WaitForExit(report.ProcessID, 10*time.Second)
		}
	})
	return command, port
}

func askClient(port int) (clientReport, bool) {
	var report clientReport
	response, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/", port))
	if err != nil {
		return report, false
	}
	defer response.Body.Close()
	return report, json.NewDecoder(response.Body).Decode(&report) == nil
}

func waitForClient(test *testing.T, port int) clientReport {
	test.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if report, isRunning := askClient(port); isRunning {
			return report
		}
	}
	test.Fatal("the client did not start")
	return clientReport{}
}

func TestClientGetsItsArgumentsAndDirectory(test *testing.T) {
	command, port := prepareClient(test)
	created := newRealLauncher(command, port)
	if state, err := created.Ensure(); state != StateStarted || err != nil {
		test.Fatalf("unexpected state %q, error %v", state, err)
	}
	report := waitForClient(test, port)
	if !slices.Equal(report.Arguments, created.arguments) || !strings.EqualFold(report.Directory, filepath.Dir(command)) {
		test.Errorf("unexpected client: %+v", report)
	}
	if state, err := created.Ensure(); state != StateRunning || err != nil {
		test.Errorf("the client is running already, got state %q, error %v", state, err)
	}
	if isRunning, err := platform.IsExecutableRunning(command); !isRunning || err != nil {
		test.Errorf("the client process was not recognized: %t, error %v", isRunning, err)
	}
	if isRunning, err := platform.IsExecutableRunning(filepath.Join(test.TempDir(), filepath.Base(command))); isRunning || err != nil {
		test.Errorf("a program with the same name in another folder is not the client: %t, error %v", isRunning, err)
	}
}

func TestClientSurvivesTheEndOfOurProcessTree(test *testing.T) {
	command, port := prepareClient(test)
	program := exec.Command(os.Args[0], simulatedProgram, command, strconv.Itoa(port))
	if err := program.Start(); err != nil {
		test.Fatal(err)
	}
	report := waitForClient(test, port)
	if report.ParentID == program.Process.Pid {
		test.Error("the client is a direct child of the program")
	}
	if output, err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(program.Process.Pid)).CombinedOutput(); err != nil {
		test.Fatalf("taskkill: %v: %s", err, output)
	}
	_ = program.Wait()
	time.Sleep(300 * time.Millisecond)
	if after, isRunning := askClient(port); !isRunning || after.ProcessID != report.ProcessID {
		test.Errorf("the client was ended together with the program: running %t", isRunning)
	}
}

func TestMissingProgramIsReported(test *testing.T) {
	state, err := newRealLauncher(filepath.Join(test.TempDir(), "missing.exe"), 1).Ensure()
	if state != StateMissing || err == nil || !strings.Contains(err.Error(), "missing.exe") {
		test.Errorf("unexpected state %q, error %v", state, err)
	}
}
