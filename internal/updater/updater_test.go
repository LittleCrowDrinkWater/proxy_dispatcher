package updater

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/web"
)

var directClients = []*http.Client{{}}

func ignoreProgress(int64, int64) {}

func TestNewerVersionsAreRecognized(test *testing.T) {
	for _, attempt := range []struct {
		version, current string
		expected         bool
	}{
		{"v0.4.0", "v0.3.9", true}, {"v0.10.0", "v0.9.0", true}, {"v1.0.0", "v0.99.99", true},
		{"v0.4.0", "v0.4.0", false}, {"v0.3.0", "v0.4.0", false},
		{"v0.4.0", "dev-1234567", false}, {"v0.4", "v0.3.0", false}, {"v0.4.0/../x", "v0.3.0", false}, {"", "v0.3.0", false},
	} {
		if result := IsNewer(attempt.version, attempt.current); result != attempt.expected {
			test.Errorf("%q after %q: got %t", attempt.version, attempt.current, result)
		}
	}
}

func TestLatestVersionIsFound(test *testing.T) {
	unreachable := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "127.0.0.1:1"})}}
	origin := startOrigin(test, "v1.2.0", nil)
	if version, err := origin.Latest(test.Context(), []*http.Client{unreachable, {}}); err != nil || version != "v1.2.0" {
		test.Errorf("the second client must be used, got %q and %v", version, err)
	}
	if _, err := origin.Latest(test.Context(), []*http.Client{unreachable}); !errors.Is(err, status.UpdateProblemUnreachable) {
		test.Errorf("unexpected error %v", err)
	}
	if _, err := startOrigin(test, "", nil).Latest(test.Context(), directClients); !errors.Is(err, status.UpdateProblemNoRelease) {
		test.Errorf("unexpected error %v", err)
	}
	if version, err := startOrigin(test, "nightly", nil).Latest(test.Context(), directClients); !errors.Is(err, status.UpdateProblemUnreachable) {
		test.Errorf("unexpected version %q, error %v", version, err)
	}
}

func TestOnlyExpectedFilesAreUnpacked(test *testing.T) {
	for _, name := range []string{"../a", "proxy_dispatcher/../../a", "proxy_dispatcher//a", "proxy_dispatcher/C:/a", "/proxy_dispatcher/a", "other/a", "a", `proxy_dispatcher\..\..\a`} {
		directory := test.TempDir()
		path := filepath.Join(directory, "package.zip")
		if err := os.WriteFile(path, newPackage(test, map[string][]byte{name: []byte("a")}), 0o600); err != nil {
			test.Fatal(err)
		}
		if files, err := unpack(path, filepath.Join(directory, "inner", "next")); !errors.Is(err, status.UpdateProblemDamaged) {
			test.Errorf("%q: got %v and %v", name, files, err)
		}
	}
}

// newProgram 准备一个已经安装的旧版本。
func newProgram(test *testing.T) Installation {
	test.Helper()
	directory := test.TempDir()
	installation := Installation{Executable: filepath.Join(directory, programFile), Version: "v1.0.0", DataDir: filepath.Join(directory, "data"), ConfigPath: filepath.Join(directory, "config.yaml")}
	if err := os.MkdirAll(filepath.Join(installation.DataDir, "logs"), 0o700); err != nil {
		test.Fatal(err)
	}
	for name, content := range map[string][]byte{programFile: testProgram(test), behaviourFile: encode(test, behaviour{Version: "v1.0.0"}), "README.md": []byte("former"), "config.yaml": []byte("mine"), "data/services.json": []byte("mine")} {
		if err := os.WriteFile(filepath.Join(directory, name), content, 0o700); err != nil {
			test.Fatal(err)
		}
	}
	return installation
}

func testProgram(test *testing.T) []byte {
	test.Helper()
	executable, err := os.Executable()
	if err != nil {
		test.Fatal(err)
	}
	content, err := os.ReadFile(executable)
	if err != nil {
		test.Fatal(err)
	}
	return content
}

func encode(test *testing.T, value any) []byte {
	test.Helper()
	content, err := json.Marshal(value)
	if err != nil {
		test.Fatal(err)
	}
	return content
}

func newerPackage(test *testing.T, simulated behaviour) []byte {
	return newPackage(test, map[string][]byte{
		"proxy_dispatcher/" + programFile:     testProgram(test),
		"proxy_dispatcher/" + behaviourFile:   encode(test, simulated),
		"proxy_dispatcher/README.md":          []byte("new"),
		"proxy_dispatcher/licenses/added.txt": []byte("new"),
		"proxy_dispatcher/data/geoip.metadb":  []byte("new"),
	})
}

// startFormer 启动旧版本，测试结束时让正在运行的那个退出。
func startFormer(test *testing.T, installation Installation) *exec.Cmd {
	test.Helper()
	command := exec.Command(installation.Executable, "run", "-config", installation.ConfigPath)
	command.SysProcAttr = platform.BackgroundProcess()
	if err := command.Start(); err != nil {
		test.Fatal(err)
	}
	go func() { _ = command.Wait() }()
	test.Cleanup(func() {
		if address, isRunning := web.FindPage(context.Background(), installation.DataDir); isRunning {
			requestExit(address)
			time.Sleep(500 * time.Millisecond)
		}
	})
	waitForVersion(test, installation, "v1.0.0")
	return command
}

func waitForVersion(test *testing.T, installation Installation, version string) string {
	test.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if address, snapshot, isRunning := web.FindRunning(test.Context(), installation.DataDir); isRunning && snapshot.Version == version {
			return address
		}
	}
	log, _ := os.ReadFile(filepath.Join(installation.DataDir, "logs", "update.log"))
	test.Fatalf("%s is not running\n%s", version, log)
	return ""
}

func expectFiles(test *testing.T, installation Installation, expected map[string]string) {
	test.Helper()
	for name, text := range expected {
		content, err := os.ReadFile(filepath.Join(filepath.Dir(installation.Executable), name))
		if string(content) != text || (text != "" && err != nil) {
			test.Errorf("%s: expected %q, got %q and %v", name, text, content, err)
		}
	}
}

func TestNewVersionTakesOver(test *testing.T) {
	test.Parallel()
	installation := newProgram(test)
	former := startFormer(test, installation)
	origin := startOrigin(test, "v1.1.0", newerPackage(test, behaviour{Version: "v1.1.0"}))
	var received, total int64
	handover, err := installation.Prepare(test.Context(), origin, directClients, "v1.1.0", func(now, all int64) { received, total = now, all })
	if err != nil || received == 0 || received != total {
		test.Fatalf("received %d of %d, error %v", received, total, err)
	}
	if handover.Files[len(handover.Files)-1] != programFile {
		test.Errorf("the program must be replaced last, got %v", handover.Files)
	}
	expectFiles(test, installation, map[string]string{"README.md": "former", "licenses/added.txt": ""})
	handover.ProcessID = former.Process.Pid
	if err := handover.Launch(installation.Executable); err != nil {
		test.Fatal(err)
	}
	requestExit(waitForVersion(test, installation, "v1.0.0"))
	waitForVersion(test, installation, "v1.1.0")
	expectFiles(test, installation, map[string]string{"README.md": "new", "licenses/added.txt": "new", "data/geoip.metadb": "new", "config.yaml": "mine", "data/services.json": "mine"})
	if result := ReadResult(installation.DataDir); result != (Result{}) {
		test.Errorf("unexpected failure %+v", result)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		err := installation.CleanUp()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			test.Fatalf("the leftover files cannot be removed: %v", err)
		}
	}
	expectFiles(test, installation, map[string]string{"update_files/handover.json": ""})
}

// 检查时没有发现、真正启动时才出现的问题，要换回原来的版本。
func TestFormerVersionReturnsWhenTheNewOneFails(test *testing.T) {
	for _, failure := range []string{"run", "page"} {
		test.Run(failure, func(test *testing.T) {
			test.Parallel()
			installation := newProgram(test)
			former := startFormer(test, installation)
			origin := startOrigin(test, "v1.1.0", newerPackage(test, behaviour{Version: "v1.1.0", Failure: failure}))
			handover, err := installation.Prepare(test.Context(), origin, directClients, "v1.1.0", ignoreProgress)
			if err != nil {
				test.Fatal(err)
			}
			handover.ProcessID = former.Process.Pid
			requestExit(waitForVersion(test, installation, "v1.0.0"))
			if err := handover.finish(test.Context(), slog.New(slog.NewTextHandler(test.Output(), nil)), patience{exit: 10 * time.Second, start: 5 * time.Second, steady: time.Second}); err == nil {
				test.Error("expected a failure")
			}
			waitForVersion(test, installation, "v1.0.0")
			expectFiles(test, installation, map[string]string{"README.md": "former", "licenses/added.txt": "", "data/geoip.metadb": "", "config.yaml": "mine", "data/services.json": "mine"})
			if result := ReadResult(installation.DataDir); result.Version != "v1.1.0" || result.Reason == "" {
				test.Errorf("unexpected result %+v", result)
			}
		})
	}
}

func TestUnsuitablePackagesAreRefused(test *testing.T) {
	test.Parallel()
	installation := newProgram(test)
	good := newerPackage(test, behaviour{Version: "v1.1.0"})
	selfBuilt := installation
	selfBuilt.Version = "dev-1234567"
	origin := startOrigin(test, "v1.1.0", good)
	corrupting := &http.Client{Transport: corruptingTransport{}}
	for name, attempt := range map[string]struct {
		installation Installation
		origin       Origin
		clients      []*http.Client
		version      string
		expected     error
	}{
		"self built":    {selfBuilt, origin, directClients, "v1.1.0", status.UpdateProblemSelfBuilt},
		"older":         {installation, origin, directClients, "v0.9.0", status.UpdateProblemNotNewer},
		"missing":       {installation, origin, directClients, "v1.2.0", status.UpdateProblemUnreachable},
		"corrupted":     {installation, origin, []*http.Client{corrupting}, "v1.1.0", status.UpdateProblemDamaged},
		"wrong version": {installation, startOrigin(test, "v1.1.0", newerPackage(test, behaviour{Version: "v1.0.5"})), directClients, "v1.1.0", status.UpdateProblemDamaged},
		"incompatible":  {installation, startOrigin(test, "v1.1.0", newerPackage(test, behaviour{Version: "v1.1.0", Failure: "check"})), directClients, "v1.1.0", status.UpdateProblemIncompatible},
	} {
		if _, err := attempt.installation.Prepare(test.Context(), attempt.origin, attempt.clients, attempt.version, ignoreProgress); !errors.Is(err, attempt.expected) {
			test.Errorf("%s: expected %v, got %v", name, attempt.expected, err)
		}
	}
	expectFiles(test, installation, map[string]string{"README.md": "former", "licenses/added.txt": ""})
}

// 没有配置文件时，检查用的是现在的数据，而不是新版本旁边的空文件夹。
func TestCheckWithoutSettingsUsesTheCurrentData(test *testing.T) {
	test.Parallel()
	installation := newProgram(test)
	installation.ConfigPath = ""
	installation.DataDir = test.TempDir()
	origin := startOrigin(test, "v1.1.0", newerPackage(test, behaviour{Version: "v1.1.0"}))
	handover, err := installation.Prepare(test.Context(), origin, directClients, "v1.1.0", ignoreProgress)
	if err != nil {
		test.Fatal(err)
	}
	if slices.Contains(handover.Files, filepath.Join("data", "geoip.metadb")) {
		test.Error("the data is somewhere else, the packaged databases must be left out")
	}
	var used map[string]string
	content, err := os.ReadFile(filepath.Join(filepath.Dir(installation.Executable), workFolder, "check.yaml"))
	if err != nil || json.Unmarshal(content, &used) != nil || used["data_dir"] != installation.DataDir {
		test.Errorf("the check used %q, error %v", content, err)
	}
}
