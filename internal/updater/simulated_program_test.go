package updater

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/web"
)

const (
	behaviourFile     = "behaviour.json"
	simulatedLifetime = time.Minute
)

// behaviour 放在程序文件旁边，决定测试程序扮演哪个版本，以及在哪一步失败。
type behaviour struct {
	Version string
	Failure string
}

// TestMain 让测试程序在带有主程序的参数时扮演它。
func TestMain(tests *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "check", "run":
			simulateProgram(os.Args[1], os.Args[2:])
		case Subcommand:
			if err := RunSubcommand(os.Args[2]); err != nil {
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
	os.Exit(tests.Run())
}

func simulateProgram(subcommand string, arguments []string) {
	executable, _ := os.Executable()
	var simulated behaviour
	content, _ := os.ReadFile(filepath.Join(filepath.Dir(executable), behaviourFile))
	_ = json.Unmarshal(content, &simulated)
	if subcommand == "version" {
		fmt.Println(simulated.Version)
		os.Exit(0)
	}
	if simulated.Failure == subcommand {
		fmt.Fprintln(os.Stderr, "error: simulated")
		os.Exit(1)
	}
	if subcommand == "check" {
		os.Exit(0)
	}
	time.AfterFunc(simulatedLifetime, func() { os.Exit(0) })
	if simulated.Failure == "page" {
		select {}
	}
	dataDir := filepath.Join(filepath.Dir(executable), "data")
	if arguments[0] == "-config" {
		dataDir = filepath.Join(filepath.Dir(arguments[1]), "data")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	snapshot := status.Snapshot{Version: simulated.Version, Phase: status.PhaseRunning, StartedAt: time.Now()}
	if err != nil || web.RecordPage(dataDir, "http://"+listener.Addr().String(), snapshot.StartedAt) != nil {
		os.Exit(1)
	}
	_ = http.Serve(listener, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/api/exit" {
			time.AfterFunc(50*time.Millisecond, func() { os.Exit(0) })
			return
		}
		_ = json.NewEncoder(writer).Encode(snapshot)
	}))
}
