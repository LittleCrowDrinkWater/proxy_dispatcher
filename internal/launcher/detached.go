package launcher

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"proxy_dispatcher/internal/platform"
)

// Subcommand 是主程序的内部子命令，后面依次是要启动的程序和它的参数，由 RunSubcommand 执行。
const Subcommand = "launch"

const intermediateTimeout = 20 * time.Second

// startDetached 通过一个随即退出的中间进程启动程序，让它不在本程序的进程树里。
// 否则强制结束整棵进程树（例如 taskkill /T）时会连带结束它，而 Ninja 来不及恢复系统 DNS，电脑会打不开网页。
func startDetached(command string, arguments []string) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate this program: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), intermediateTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, executable, append([]string{Subcommand, command}, arguments...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("start %s: %w: %s", filepath.Base(command), err, strings.TrimSpace(string(output)))
	}
	return nil
}

// RunSubcommand 启动程序后立即返回，不等它结束。
func RunSubcommand(arguments []string) error {
	command := exec.Command(arguments[0], arguments[1:]...)
	command.Dir = filepath.Dir(arguments[0])
	command.SysProcAttr = platform.BackgroundProcess()
	return command.Start()
}
