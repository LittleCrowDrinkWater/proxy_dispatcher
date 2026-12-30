package elevation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
)

const (
	taskFolder = `\ProxyDispatcher`
	taskName   = taskFolder + `\core_host`
)

// NewInstallation 描述供 dataDir 使用的安装，corePath 是配置里填写的 mihomo。不改动任何文件。
func NewInstallation(dataDir, corePath string) (Installation, error) {
	programs, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return Installation{}, fmt.Errorf("locate the program files folder: %w", err)
	}
	return Installation{directory: filepath.Join(programs, "proxy_dispatcher"), dataDir: dataDir, corePath: corePath}, nil
}

// Ensure 在需要时安装或更新，此时 Windows 会请用户授权，一直等到用户回答。
func (installation Installation) Ensure(context.Context) error {
	if installation.isCurrent() {
		return nil
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate this program: %w", err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("identify the current user: %w", err)
	}
	logPath := installLogPath(installation.dataDir)
	_ = os.Remove(logPath)
	exitCode, err := platform.RunElevated(executable, []string{InstallSubcommand, installation.dataDir, installation.corePath, user.User.Sid.String()})
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return status.ErrElevationRefused
	}
	if err != nil {
		return err
	}
	if exitCode != 0 {
		reason, _ := os.ReadFile(logPath)
		return fmt.Errorf("the installation failed: %s", strings.TrimSpace(string(reason)))
	}
	if !installation.IsUsable() {
		return errors.New("the installation is incomplete")
	}
	return nil
}

// Launch 通过计划任务启动宿主进程，不需要授权。
func (installation Installation) Launch(ctx context.Context) error {
	return runScheduler(ctx, "/run", "/tn", taskName)
}

// Install 复制文件并登记计划任务，必须以管理员权限运行。
func Install(dataDir, corePath, userID string) (err error) {
	defer func() {
		if err != nil {
			_ = os.WriteFile(installLogPath(dataDir), []byte(err.Error()), 0o600)
		}
	}()
	// 它会原样写进计划任务的权限设置
	if _, err := windows.StringToSid(userID); err != nil {
		return fmt.Errorf("the user id is not valid: %w", err)
	}
	installation, err := NewInstallation(dataDir, corePath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(installation.directory, 0o755); err != nil {
		return fmt.Errorf("create the installation folder: %w", err)
	}
	// 最后才写回安装记录，中途失败时不会被当成已经装好
	if err := os.Remove(installation.path(manifestFileName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("replace the previous installation: %w", err)
	}
	if err := installation.copyFiles(); err != nil {
		return err
	}
	if err := installation.registerTask(userID); err != nil {
		return err
	}
	digest, err := digestOf(installation.path(coreFileName))
	if err != nil {
		return err
	}
	content, err := json.MarshalIndent(manifest{HostVersion: hostVersion, DataDir: dataDir, CoreDigest: digest}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(installation.path(manifestFileName), content, 0o644)
}

func (installation Installation) copyFiles() error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate this program: %w", err)
	}
	program, err := os.ReadFile(executable)
	if err != nil {
		return fmt.Errorf("read this program: %w", err)
	}
	if err := makeWindowless(program); err != nil {
		return err
	}
	core, err := os.ReadFile(installation.corePath)
	if err != nil {
		return fmt.Errorf("read the core: %w", err)
	}
	for name, content := range map[string][]byte{hostFileName: program, coreFileName: core} {
		if err := platform.ReplaceFile(installation.path(name), content); err != nil {
			return fmt.Errorf("install %s: %w", name, err)
		}
	}
	return nil
}

func (installation Installation) registerTask(userID string) error {
	definitionPath := installation.path("task.xml")
	arguments := windows.ComposeCommandLine([]string{HostSubcommand, installation.dataDir})
	if err := os.WriteFile(definitionPath, taskDefinition(userID, installation.path(hostFileName), arguments), 0o644); err != nil {
		return fmt.Errorf("write the task definition: %w", err)
	}
	defer os.Remove(definitionPath)
	return runScheduler(context.Background(), "/create", "/f", "/tn", taskName, "/xml", definitionPath)
}

// RequestUninstall 在需要时先请用户授权，再删除计划任务和安装的文件。
func RequestUninstall() error {
	if platform.IsElevated() {
		return uninstall()
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate this program: %w", err)
	}
	exitCode, err := platform.RunElevated(executable, []string{UninstallSubcommand})
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return status.ErrElevationRefused
	}
	if err == nil && exitCode != 0 {
		err = errors.New("the files are in use, turn off the tun and try again")
	}
	return err
}

func uninstall() error {
	installation, err := NewInstallation("", "")
	if err != nil {
		return err
	}
	if _, err := os.Stat(installation.directory); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err := runScheduler(context.Background(), "/delete", "/f", "/tn", taskName); err != nil {
		return err
	}
	for _, name := range []string{manifestFileName, hostFileName, coreFileName} {
		if err := os.Remove(installation.path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s, turn off the tun first: %w", name, err)
		}
	}
	return os.Remove(installation.directory)
}

func runScheduler(ctx context.Context, arguments ...string) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return fmt.Errorf("locate the system folder: %w", err)
	}
	command := exec.CommandContext(ctx, filepath.Join(system, "schtasks.exe"), arguments...)
	command.SysProcAttr = platform.BackgroundProcess()
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("task scheduler %s: %w: %s", arguments[0], err, strings.TrimSpace(platform.DecodeConsoleText(output)))
	}
	return nil
}
