package updater

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
)

const (
	programFile = "proxy_dispatcher.exe"
	// workFolder 在程序所在的文件夹里：和程序在同一个磁盘才能直接改名，也能提前发现没有写入权限
	workFolder   = "update_files"
	checkTimeout = 90 * time.Second
)

// Installation 是正在运行的这一份程序。
type Installation struct {
	// Executable 是程序文件的位置
	Executable string
	// Version 是它的版本号
	Version string
	DataDir string
	// ConfigPath 为空时使用内置的设置
	ConfigPath string
}

// Prepare 下载 version，确认它完整，并且能使用现在的设置。正在使用的文件不受影响。
func (installation Installation) Prepare(ctx context.Context, origin Origin, clients []*http.Client, version string, report func(received, total int64)) (*Handover, error) {
	if !IsRelease(installation.Version) {
		return nil, status.UpdateProblemSelfBuilt
	}
	if !IsNewer(version, installation.Version) {
		return nil, status.UpdateProblemNotNewer
	}
	handover := installation.handover(version)
	if err := errors.Join(os.RemoveAll(handover.workPath()), os.MkdirAll(handover.workPath("next"), 0o755)); err != nil {
		return nil, fmt.Errorf("%w: %w", status.UpdateProblemFolder, err)
	}
	archive := handover.workPath("package.zip")
	if err := origin.download(ctx, clients, version, archive, report); err != nil {
		return nil, err
	}
	files, err := unpack(archive, handover.workPath("next"))
	if err != nil {
		return nil, err
	}
	_ = os.Remove(archive)
	// 数据放在别处时，包里的数据库用不上
	usesPackagedData := strings.EqualFold(filepath.Clean(installation.DataDir), handover.programPath("data"))
	for _, file := range files {
		if usesPackagedData || !strings.HasPrefix(file, "data"+string(filepath.Separator)) {
			handover.Files = append(handover.Files, file)
		}
	}
	// 程序文件最后才换：中途断电时，留下来的还是能启动的旧程序
	slices.SortStableFunc(handover.Files, func(first, second string) int {
		return cmp.Compare(strings.Count(first, programFile), strings.Count(second, programFile))
	})
	if err := handover.rehearse(ctx); err != nil {
		return nil, err
	}
	return handover, nil
}

// CleanUp 删除上一次更新留下的文件。负责更新的进程不能删除自己，所以由新版本来做。
func (installation Installation) CleanUp() error {
	folder := installation.handover("").workPath()
	if _, err := os.Stat(folder); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return os.RemoveAll(folder)
}

func (installation Installation) handover(version string) *Handover {
	return &Handover{
		ProcessID: os.Getpid(), ProgramDir: filepath.Dir(installation.Executable), DataDir: installation.DataDir,
		ConfigPath: installation.ConfigPath, Former: installation.Version, Version: version,
	}
}

// rehearse 让新版本报告自己的版本号，再校验现在的设置。
func (handover *Handover) rehearse(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	next := handover.workPath("next", programFile)
	run := func(arguments ...string) (string, error) {
		command := exec.CommandContext(ctx, next, arguments...)
		command.Dir = handover.ProgramDir
		command.SysProcAttr = platform.BackgroundProcess()
		output, err := command.CombinedOutput()
		return strings.TrimSpace(string(output)), err
	}
	if version, err := run("version"); err != nil || version != handover.Version {
		return fmt.Errorf("%w: the program reports %q, %v", status.UpdateProblemDamaged, version, err)
	}
	// 没有配置文件时，新版本会在自己旁边找数据，所以要告诉它现在的数据在哪里
	arguments := handover.settingsArguments()
	if handover.ConfigPath == "" {
		content, err := json.Marshal(map[string]string{"data_dir": handover.DataDir})
		if err != nil {
			return err
		}
		path := handover.workPath("check.yaml")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			return fmt.Errorf("%w: %w", status.UpdateProblemFolder, err)
		}
		arguments = []string{"-config", path}
	}
	if output, err := run(append([]string{"check"}, arguments...)...); err != nil {
		return fmt.Errorf("%w: %s", status.UpdateProblemIncompatible, output)
	}
	return nil
}
