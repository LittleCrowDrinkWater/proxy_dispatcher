package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/transfer"
)

// newComputer 准备一台电脑的文件夹和配置文件，content 写在这台电脑自己的配置后面。
func newComputer(test *testing.T, content string) *settings.Settings {
	test.Helper()
	base, _ := newPortSettings(test)
	directory := test.TempDir()
	path := filepath.Join(directory, "config.yaml")
	own := fmt.Sprintf("listen_port: %d\nweb_port: %d\nprobe_slots: 2\nchina_direct: false\ncore:\n  path: '%s'\n", base.ListenPort, base.WebPort, base.Core.Path)
	if err := os.WriteFile(path, []byte(own+content), 0o600); err != nil {
		test.Fatal(err)
	}
	loaded, err := settings.Load(path)
	if err != nil {
		test.Fatal(err)
	}
	return loaded
}

func newUsedComputer(test *testing.T) *settings.Settings {
	test.Helper()
	_, client := startFakeClient(test, "client")
	nodes := filepath.Join(test.TempDir(), "airport.yaml")
	if err := os.WriteFile(nodes, []byte("proxies:\n  - {name: 日本01, type: trojan, server: 192.0.2.2, port: 443, password: a}\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	return newComputer(test, fmt.Sprintf(`sources:
  - {name: client, type: local_proxy, endpoint: '%s', launch: {command: '%s'}}
  - {name: airport, type: subscription, path: '%s'}
services:
  - {name: work, match: [work.test], outlets: [client]}
  - {name: global, match: [default], outlets: [airport, client]}
`, client.Endpoint, filepath.Join(filepath.Dir(nodes), "client.exe"), nodes))
}

func exportFrom(test *testing.T, configured *settings.Settings) transfer.File {
	test.Helper()
	var file transfer.File
	call(test, configured, http.MethodPost, "/api/configuration_export", `{"valid_hours":24}`, http.StatusOK, &file)
	return file
}

func encodeFile(test *testing.T, file transfer.File) string {
	test.Helper()
	content, err := json.Marshal(file)
	if err != nil {
		test.Fatal(err)
	}
	return string(content)
}

func TestConfigurationMovesToAnotherComputer(test *testing.T) {
	test.Parallel()
	former := newUsedComputer(test)
	source := &restartingProgram{}
	startProgram(test, former, source)
	waitUntil(test, "the first computer is running", func() bool { return source.isRunning(1) })
	send(test, former, http.MethodPut, "services/video", "", http.StatusNoContent)
	send(test, former, http.MethodPut, "page_rules", `{"kind":"site","value":"video.test","action":"service","service":"video"}`, http.StatusNoContent)
	send(test, former, http.MethodPut, "source_order", `{"sources":["client","airport"]}`, http.StatusNoContent)
	file := exportFrom(test, former)
	if remaining := time.Until(file.ExpiresAt); remaining > 24*time.Hour || remaining < 23*time.Hour {
		test.Errorf("the file expires in %s", remaining)
	}
	if strings.Contains(file.Config, filepath.Base(former.Core.Path)) || strings.Contains(file.Config, "client.exe") {
		test.Errorf("the file contains paths of the first computer:\n%s", file.Config)
	}

	latter := newComputer(test, "")
	target := &restartingProgram{}
	startProgram(test, latter, target)
	waitUntil(test, "the second computer is running", func() bool { return target.isRunning(1) })
	var report status.ImportReport
	call(test, latter, http.MethodPost, "/api/configuration_import", encodeFile(test, file), http.StatusOK, &report)
	if !slices.Equal(report.StaticSources, []string{"airport"}) || !slices.Equal(report.ProgramSources, []string{"client"}) {
		test.Errorf("unexpected report %+v", report)
	}
	if content, err := os.ReadFile(filepath.Join(report.BackupDirectory, "config.yaml")); err != nil || !strings.Contains(string(content), "probe_slots") {
		test.Errorf("the former configuration was not kept: %v", err)
	}
	waitUntil(test, "the second computer uses the configuration", func() bool { return target.isRunning(2) })
	for _, host := range []string{"work.test", "video.test", "any.test"} {
		waitUntil(test, host+" is opened", func() bool { return fetch(test, latter, host) == "client" })
	}
	snapshot := fetchStatus(test, latter)
	var names, sources []string
	for _, service := range snapshot.Services {
		names = append(names, service.Name)
	}
	for _, described := range snapshot.Sources {
		sources = append(sources, described.Name)
	}
	if !slices.Equal(names, []string{"work", "global", "video"}) || !slices.Equal(sources, []string{"client", "airport"}) {
		test.Errorf("unexpected services %v and sources %v", names, sources)
	}
	if !slices.ContainsFunc(snapshot.Outlets, func(candidate status.Outlet) bool { return strings.Contains(candidate.Name, "日本01") }) {
		test.Error("the nodes of the local file are missing")
	}

	// 以后再次启动时直接读取写好的配置文件
	reloaded, err := settings.Load(latter.ConfigPath)
	if err != nil {
		test.Fatal(err)
	}
	if reloaded.ListenPort != latter.ListenPort || reloaded.Core != latter.Core || len(reloaded.Sources) != 2 || reloaded.Sources[0].Launch.Command != "" {
		test.Errorf("unexpected configuration %+v", reloaded)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(latter.DataDir, "import_check_*")); len(leftovers) > 0 {
		test.Errorf("temporary files were left: %v", leftovers)
	}
}

func TestUnusableFilesLeaveTheProgramAlone(test *testing.T) {
	test.Parallel()
	configured := newUsedComputer(test)
	program := &restartingProgram{}
	startProgram(test, configured, program)
	waitUntil(test, "the program is running", func() bool { return program.isRunning(1) })
	before, err := os.ReadFile(configured.ConfigPath)
	if err != nil {
		test.Fatal(err)
	}
	for expected, change := range map[settings.Problem]func(file *transfer.File){
		settings.ProblemTransferExpired: func(file *transfer.File) { file.ExpiresAt = time.Now().Add(-time.Second) },
		settings.ProblemTransferInvalid: func(file *transfer.File) { file.Choices["services.json"] = json.RawMessage(`{"added":["a  b"]}`) },
	} {
		file := exportFrom(test, configured)
		change(&file)
		if _, err := program.current.Load().ImportConfiguration(test.Context(), file); !errors.Is(err, expected) {
			test.Errorf("expected %q, got %v", expected, err)
		}
	}
	// 只有 mihomo 才能发现的问题
	file := exportFrom(test, configured)
	file.Config = strings.Replace(file.Config, "services:", "  - {name: broken, type: subscription, links: ['trojan://a@192.0.2.1:443'], exclude: '(?<!a)b('}\nservices:", 1)
	if _, err := program.current.Load().ImportConfiguration(test.Context(), file); err == nil {
		test.Error("expected the configuration to be refused")
	}
	call(test, configured, http.MethodPost, "/api/configuration_import", "text", http.StatusUnprocessableEntity, nil)
	call(test, configured, http.MethodPost, "/api/configuration_export", `{"valid_hours":169}`, http.StatusUnprocessableEntity, nil)
	after, err := os.ReadFile(configured.ConfigPath)
	if err != nil || string(after) != string(before) || program.starts.Load() != 1 {
		test.Errorf("the program was disturbed: %v", err)
	}
	if answer := fetch(test, configured, "work.test"); answer != "client" {
		test.Errorf("the proxy stopped working: %q", answer)
	}
}

func TestFormerConfigurationReturnsWhenTheImportedOneDoesNotStart(test *testing.T) {
	test.Parallel()
	configured := newUsedComputer(test)
	program := &restartingProgram{adjust: func(start int32, dispatcher *Dispatcher) {
		if start == 2 {
			dispatcher.options.ConfigPath = filepath.Join(configured.DataDir, "missing", "core_config.yaml")
		}
	}}
	startProgram(test, configured, program)
	waitUntil(test, "the program is running", func() bool { return program.isRunning(1) })
	before, err := os.ReadFile(configured.ConfigPath)
	if err != nil {
		test.Fatal(err)
	}
	file := exportFrom(test, configured)
	file.Config = "sources: []\n"
	call(test, configured, http.MethodPost, "/api/configuration_import", encodeFile(test, file), http.StatusOK, nil)
	waitUntil(test, "the program is running with the former configuration", func() bool { return program.isRunning(3) })
	if after, err := os.ReadFile(configured.ConfigPath); err != nil || string(after) != string(before) {
		test.Errorf("the configuration file was not restored: %v\n%s", err, after)
	}
	waitUntil(test, "the former service works", func() bool { return fetch(test, configured, "work.test") == "client" })
}
