package updater

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
)

const (
	handoverFile = "handover.json"
	updaterFile  = "updater.exe"
)

// Handover 是交给更新进程的内容，那时原来的程序已经退出。
type Handover struct {
	ProcessID  int    `json:"process_id"`
	ProgramDir string `json:"program_dir"`
	DataDir    string `json:"data_dir"`
	ConfigPath string `json:"config_path"`
	Former     string `json:"former"`
	Version    string `json:"version"`
	// Files 是要换上的文件相对于程序文件夹的位置
	Files []string `json:"files"`
}

// Launch 启动更新进程，之后调用者应该尽快退出。更新进程是现在这个程序的副本，因为原来的文件要被替换。
func (handover *Handover) Launch(executable string) error {
	content, err := json.Marshal(handover)
	if err != nil {
		return err
	}
	program, err := os.ReadFile(executable)
	if err != nil {
		return fmt.Errorf("read this program: %w", err)
	}
	for name, content := range map[string][]byte{handoverFile: content, updaterFile: program} {
		if err := os.WriteFile(handover.workPath(name), content, 0o700); err != nil {
			return fmt.Errorf("%w: %w", status.UpdateProblemFolder, err)
		}
	}
	command := exec.Command(handover.workPath(updaterFile), Subcommand, handover.workPath(handoverFile))
	command.Dir = handover.ProgramDir
	command.SysProcAttr = platform.BackgroundProcess()
	if err := command.Start(); err != nil {
		return fmt.Errorf("start the updater: %w", err)
	}
	return command.Process.Release()
}

// settingsArguments 让程序使用和原来一样的设置。旧版本会这样启动新版本，所以这些参数不能改名。
func (handover *Handover) settingsArguments() []string {
	if handover.ConfigPath == "" {
		return []string{"-no_config"}
	}
	return []string{"-config", handover.ConfigPath}
}

func (handover *Handover) programPath(names ...string) string {
	return filepath.Join(append([]string{handover.ProgramDir}, names...)...)
}

func (handover *Handover) workPath(names ...string) string {
	return handover.programPath(append([]string{workFolder}, names...)...)
}
