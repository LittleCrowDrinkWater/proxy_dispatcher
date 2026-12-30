package app

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"proxy_dispatcher/internal/elevation"
	"proxy_dispatcher/internal/launcher"
	"proxy_dispatcher/internal/platform"
)

const (
	simulatedNinjaRole     = "simulated_ninja"
	simulatedNinjaLifetime = time.Minute
	launchedNode           = "launched node"
)

// simulatedNinja 在单独的进程里模拟 Ninja 的后台：先启动内核并打开 TUN，再自动打开节点端口，此时 TUN 会被关掉。
type simulatedNinja struct {
	mutex         sync.Mutex
	nodePort      string
	kernelRunning bool
	portsOpen     bool
	tunEnabled    bool
	Modifications []string
	ProcessID     int
}

// TestMain 让测试程序在带有特定参数时扮演中间进程、运行内核的宿主或者 Ninja 的后台。
func TestMain(tests *testing.M) {
	if len(os.Args) > 3 && os.Args[1] == simulatedNinjaRole {
		runSimulatedNinja(os.Args[2], os.Args[3])
		os.Exit(1)
	}
	if len(os.Args) > 3 && os.Args[1] == simulatedHostRole {
		if elevation.RunHost(os.Args[2], os.Args[3], slog.New(slog.DiscardHandler)) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if len(os.Args) > 2 && os.Args[1] == launcher.Subcommand {
		if err := launcher.RunSubcommand(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(tests.Run())
}

func runSimulatedNinja(port, nodePort string) {
	time.AfterFunc(simulatedNinjaLifetime, func() { os.Exit(0) })
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", nodePort))
	if err != nil {
		return
	}
	go serveNode(listener, launchedNode)
	ninja := &simulatedNinja{nodePort: nodePort, ProcessID: os.Getpid()}
	time.AfterFunc(700*time.Millisecond, func() { ninja.update(func() { ninja.kernelRunning, ninja.tunEnabled = true, true }) })
	time.AfterFunc(1400*time.Millisecond, func() { ninja.update(func() { ninja.portsOpen, ninja.tunEnabled = true, false }) })
	_ = http.ListenAndServe(net.JoinHostPort("127.0.0.1", port), ninja)
}

func (ninja *simulatedNinja) update(change func()) {
	ninja.mutex.Lock()
	defer ninja.mutex.Unlock()
	change()
}

func (ninja *simulatedNinja) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	ninja.mutex.Lock()
	defer ninja.mutex.Unlock()
	path := strings.TrimPrefix(request.URL.Path, "/api/")
	if request.Method == http.MethodPost {
		ninja.Modifications = append(ninja.Modifications, path)
	}
	switch path {
	case "config":
		_, _ = io.WriteString(writer, `{"auto_start_kernel":true,"tun_mode":true,"connector_enabled":true}`)
	case "kernel/status":
		fmt.Fprintf(writer, `{"running":%t}`, ninja.kernelRunning)
	case "connector/status":
		fmt.Fprintf(writer, `{"running":%t,"endpoints":[{"name":"日本01","port":%s}]}`, ninja.portsOpen, ninja.nodePort)
	case "tun/status":
		fmt.Fprintf(writer, `{"tun_enabled":%t}`, ninja.tunEnabled)
	case "tun/enable":
		ninja.tunEnabled = true
	case "kernel/stop":
		ninja.kernelRunning = false
	case "exit":
		os.Exit(0)
	default:
		_ = json.NewEncoder(writer).Encode(ninja)
	}
}

// copyTestProgram 把测试程序复制成单独的文件，否则测试程序自己会被认成正在运行的客户端。
func copyTestProgram(test *testing.T, name string) string {
	test.Helper()
	original, err := os.Open(os.Args[0])
	if err != nil {
		test.Fatal(err)
	}
	defer original.Close()
	path := filepath.Join(test.TempDir(), name)
	copied, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		test.Fatal(err)
	}
	if _, err := io.Copy(copied, original); err != nil {
		test.Fatal(err)
	}
	if err := copied.Close(); err != nil {
		test.Fatal(err)
	}
	return path
}

func inspectSimulatedNinja(test *testing.T, address string) *simulatedNinja {
	test.Helper()
	response, err := http.Get(address + "/api/inspect")
	if err != nil {
		test.Fatalf("the client is not running: %v", err)
	}
	defer response.Body.Close()
	inspected := new(simulatedNinja)
	if err := json.NewDecoder(response.Body).Decode(inspected); err != nil {
		test.Fatal(err)
	}
	return inspected
}

func stopSimulatedNinja(address string) {
	response, err := http.Get(address + "/api/inspect")
	if err != nil {
		return
	}
	defer response.Body.Close()
	inspected := new(simulatedNinja)
	if json.NewDecoder(response.Body).Decode(inspected) != nil {
		return
	}
	_, _ = http.Get(address + "/api/exit")
	platform.WaitForExit(inspected.ProcessID, 10*time.Second)
}
