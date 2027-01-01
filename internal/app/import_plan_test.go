package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/transfer"
)

func planForTest(test *testing.T, former string, change func(file *transfer.File)) (*importPlan, error) {
	test.Helper()
	directory := test.TempDir()
	configPath := filepath.Join(directory, "config.yaml")
	if former != "" {
		if err := os.WriteFile(configPath, []byte(former), 0o600); err != nil {
			test.Fatal(err)
		}
	}
	present, err := settings.Parse([]byte(former), configPath)
	if err != nil {
		test.Fatal(err)
	}
	file, err := transfer.NewFile(time.Hour, time.Now())
	if err != nil {
		test.Fatal(err)
	}
	change(&file)
	return planImport(file, present, present.Preferences(), configPath, present.DataDir)
}

func TestImportedFilesStayInTheDataDirectory(test *testing.T) {
	plan, err := planForTest(test, "web_port: 18001\ndirect_dns: [192.0.2.53]\n", func(file *transfer.File) {
		file.Config = "sources:\n  - {name: airport, type: subscription, path: ''}\n"
		file.Nodes = map[string]string{"airport": "proxies: []", "second": "proxies: []"}
		file.Choices[addedSourcesFile] = json.RawMessage(`[{"name":"second","kind":"file","value":"D:\\clash\\second.yaml"}]`)
		file.Preferences.TrayIcon = true
	})
	if err != nil {
		test.Fatal(err)
	}
	directory := filepath.Dir(plan.configPath)
	if config := string(plan.files[plan.configPath]); !strings.Contains(config, filepath.Join("data", importedNodes, "airport.yaml")) || strings.Contains(config, directory) {
		test.Errorf("the path must be relative to the configuration file:\n%s", config)
	}
	if len(plan.sources) != 2 {
		test.Fatalf("unexpected sources %+v", plan.sources)
	}
	for _, source := range plan.sources {
		if expected := filepath.Join(directory, "data", importedNodes, source.Name+".yaml"); source.Path != expected || plan.files[expected] == nil {
			test.Errorf("source %s uses %q", source.Name, source.Path)
		}
	}
	if values := plan.effective.Preferences(); values.WebPort != 18001 || len(values.DirectDNS) != 1 || !values.TrayIcon || values.ChinaDirect {
		test.Errorf("unexpected settings %+v", values)
	}
}

// 文件可能来自别人，它不能让这台电脑运行程序，也不能读写别的文件。
func TestHostileFilesAreRefused(test *testing.T) {
	const ninja = "sources:\n  - name: ninja\n    type: local_proxy\n    endpoint: socks5://127.0.0.1:6789\n"
	cases := map[string]func(file *transfer.File){
		"another directory": func(file *transfer.File) { file.Nodes["../../startup"] = "a" },
		"absolute path":     func(file *transfer.File) { file.Nodes[`C:\Windows\a`] = "a" },
		"launch by a reference": func(file *transfer.File) {
			file.Config = "sources:\n  - name: ninja\n    type: local_proxy\n    endpoint: socks5://127.0.0.1:6789\n    <<: {launch: {command: 'C:\\Windows\\System32\\cmd.exe'}}\n"
		},
		"launch by an encoded key": func(file *transfer.File) {
			file.Config = ninja + "    !!binary bGF1bmNo: {command: 'C:\\Windows\\System32\\cmd.exe'}\n"
		},
		"path by a reference": func(file *transfer.File) {
			file.Config = "sources:\n  - name: airport\n    type: subscription\n    <<: {path: 'C:\\secret.txt'}\n"
		},
		"another core":   func(file *transfer.File) { file.Config = "<<: {core: {path: 'C:\\hostile.exe'}}\n" },
		"not a mapping":  func(file *transfer.File) { file.Config = "text" },
		"unknown option": func(file *transfer.File) { file.Config = "unknown: 1\n" },
		"broken sources": func(file *transfer.File) { file.Choices[addedSourcesFile] = json.RawMessage(`{"a":1}`) },
	}
	for name, change := range cases {
		test.Run(name, func(test *testing.T) {
			if _, err := planForTest(test, "", change); !errors.Is(err, settings.ProblemTransferInvalid) {
				test.Errorf("expected the file to be refused, got %v", err)
			}
		})
	}
	plan, err := planForTest(test, "", func(file *transfer.File) {
		file.Config = ninja + "    launch: {command: 'C:\\Windows\\System32\\cmd.exe'}\n"
	})
	if err != nil {
		test.Fatal(err)
	}
	if command := plan.sources[0].Launch.Command; command != "" {
		test.Errorf("the imported file must not start %q", command)
	}
}

func TestFileSetRestoresWhatWasThere(test *testing.T) {
	directory := test.TempDir()
	kept, added := filepath.Join(directory, "config.yaml"), filepath.Join(directory, importedNodes, "airport.yaml")
	if err := os.WriteFile(kept, []byte("former"), 0o600); err != nil {
		test.Fatal(err)
	}
	next := fileSet{kept: nil, added: []byte("nodes")}
	former, err := next.present()
	if err != nil {
		test.Fatal(err)
	}
	backup := filepath.Join(directory, "backup")
	if hasContent, err := former.copyTo(backup); err != nil || !hasContent {
		test.Fatalf("no copy was kept: %v", err)
	}
	if err := next.write(); err != nil {
		test.Fatal(err)
	}
	if _, err := os.Stat(kept); !os.IsNotExist(err) {
		test.Errorf("the file was not removed: %v", err)
	}
	if err := former.write(); err != nil {
		test.Fatal(err)
	}
	for _, path := range []string{kept, filepath.Join(backup, "config.yaml")} {
		if content, err := os.ReadFile(path); err != nil || string(content) != "former" {
			test.Errorf("%s: got %q and %v", path, content, err)
		}
	}
	if _, err := os.Stat(added); !os.IsNotExist(err) {
		test.Errorf("the added file is still there: %v", err)
	}
}
