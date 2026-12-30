package elevation

import (
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestTaskDefinitionKeepsSpecialCharacters(test *testing.T) {
	const command, arguments = `C:\Program Files\R&D <1>\host.exe`, `core_host "D:\my data"`
	content := taskDefinition("S-1-5-21-1", command, arguments)
	units := make([]uint16, len(content)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(content[i*2:])
	}
	if units[0] != 0xFEFF {
		test.Fatal("the byte order mark is missing")
	}
	text := strings.Replace(string(utf16.Decode(units[1:])), ` encoding="UTF-16"`, "", 1)
	var task struct {
		User      string `xml:"Principals>Principal>UserId"`
		Command   string `xml:"Actions>Exec>Command"`
		Arguments string `xml:"Actions>Exec>Arguments"`
	}
	if err := xml.Unmarshal([]byte(text), &task); err != nil {
		test.Fatal(err)
	}
	if task.User != "S-1-5-21-1" || task.Command != command || task.Arguments != arguments {
		test.Errorf("unexpected task %+v", task)
	}
}

func TestInstallationIsReusedUntilSomethingChanges(test *testing.T) {
	directory := test.TempDir()
	installation := Installation{directory: directory, dataDir: `D:\data`, corePath: filepath.Join(test.TempDir(), "core.exe")}
	write := func(path, content string) {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			test.Fatal(err)
		}
	}
	install := func(version int, dataDir string) {
		digest, err := digestOf(installation.path(coreFileName))
		if err != nil {
			test.Fatal(err)
		}
		content, _ := json.Marshal(manifest{HostVersion: version, DataDir: dataDir, CoreDigest: digest})
		write(installation.path(manifestFileName), string(content))
	}
	if installation.IsUsable() {
		test.Error("nothing is installed yet")
	}
	write(installation.corePath, "first")
	write(installation.path(coreFileName), "first")
	write(installation.path(hostFileName), "host")
	install(hostVersion, installation.dataDir)
	if !installation.IsUsable() || !installation.isCurrent() {
		test.Error("a complete installation must be reused")
	}
	write(installation.corePath, "second")
	if !installation.IsUsable() || installation.isCurrent() {
		test.Error("an updated core must be offered, but the installed one still works")
	}
	install(hostVersion, `D:\other`)
	if installation.IsUsable() {
		test.Error("the task points to another data directory")
	}
	install(hostVersion-1, installation.dataDir)
	if installation.IsUsable() {
		test.Error("the installed host is too old")
	}
	install(hostVersion, installation.dataDir)
	if err := os.Remove(installation.path(hostFileName)); err != nil {
		test.Fatal(err)
	}
	if installation.IsUsable() {
		test.Error("the host is missing")
	}
}

func TestSubcommandsAreRecognized(test *testing.T) {
	cases := map[string]bool{
		"core_host D:\\data": true, "install_tun data core sid": true, "uninstall_tun": true,
		"run": false, "check -config config.yaml": false, "core_host": false, "install_tun data": false,
	}
	for text, expected := range cases {
		if actual := IsSubcommand(strings.Fields(text)); actual != expected {
			test.Errorf("%q: expected %t", text, expected)
		}
	}
	if IsSubcommand(nil) {
		test.Error("no arguments")
	}
}
