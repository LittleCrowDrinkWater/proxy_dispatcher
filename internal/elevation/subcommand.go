package elevation

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"proxy_dispatcher/internal/platform"
)

// IsSubcommand 判断命令行参数是否应该交给 RunSubcommand。
func IsSubcommand(arguments []string) bool {
	switch {
	case len(arguments) == 2:
		return arguments[0] == HostSubcommand
	case len(arguments) == 4:
		return arguments[0] == InstallSubcommand
	default:
		return len(arguments) == 1 && arguments[0] == UninstallSubcommand
	}
}

func RunSubcommand(arguments []string) error {
	switch arguments[0] {
	case HostSubcommand:
		return runHostSubcommand(arguments[1])
	case InstallSubcommand:
		return Install(arguments[1], arguments[2], arguments[3])
	default:
		return RequestUninstall()
	}
}

// runHostSubcommand 把结果写进日志文件，因为宿主没有窗口，也没有人读取它的输出。
func runHostSubcommand(dataDir string) error {
	file, err := os.OpenFile(HostLogPath(dataDir), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("open the core host log: %w", err)
	}
	defer file.Close()
	logger := slog.New(slog.NewTextHandler(file, nil))
	corePath, err := InstalledCorePath()
	if err == nil && !platform.IsElevated() {
		err = errors.New("administrator rights are missing, this account may not be an administrator")
	}
	if err == nil {
		// 主程序已经确认其他客户端的 TUN 都关闭了
		adapters, resetError := platform.ResetDanglingDNS()
		logger.Info("checked leftover dns settings", "reset", adapters, "error", resetError)
		err = RunHost(corePath, dataDir, logger)
	}
	if err != nil {
		logger.Error("core host stopped", "error", err)
	}
	return err
}
