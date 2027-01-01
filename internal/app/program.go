package app

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/starter"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/updater"
)

var errExitRequested = errors.New("the user asked to exit on the page")

// Program 返回版本和开机启动的状态。
func (dispatcher *Dispatcher) Program() (status.Program, error) {
	described := status.Program{Version: dispatcher.installation.Version, IsUpdatable: updater.IsRelease(dispatcher.installation.Version), Update: dispatcher.describeUpdate()}
	expected, err := dispatcher.autostartArguments()
	if err != nil {
		return described, err
	}
	registered, err := dispatcher.autostart.Arguments()
	if errors.Is(err, errors.ErrUnsupported) {
		described.Autostart.State = status.AutostartUnsupported
		return described, nil
	}
	if err != nil {
		return described, err
	}
	switch {
	case len(registered) == 0:
		described.Autostart.State = status.AutostartOff
	case slices.EqualFunc(registered, expected, strings.EqualFold):
		described.Autostart.State = status.AutostartOn
	default:
		described.Autostart = status.Autostart{State: status.AutostartOther, Program: registered[0]}
	}
	return described, nil
}

// SetAutostart 打开或关闭开机启动，马上生效，不影响正在运行的代理。
func (dispatcher *Dispatcher) SetAutostart(isOn bool) error {
	if !isOn {
		return dispatcher.autostart.Remove()
	}
	arguments, err := dispatcher.autostartArguments()
	if err != nil {
		return err
	}
	return dispatcher.autostart.Set(arguments)
}

// autostartArguments 返回登录时要运行的程序和参数。那时的工作目录不确定，所以都用绝对路径。
func (dispatcher *Dispatcher) autostartArguments() ([]string, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("locate this program: %w", err)
	}
	usual, err := settings.BesideProgram()
	if err != nil {
		return nil, err
	}
	arguments := []string{executable, starter.Subcommand, starter.QuietFlag}
	// 程序旁边的配置文件不写进登记，这样以后添加或者删除它都不影响启动
	if path := dispatcher.settings.ConfigPath; path != "" && !strings.EqualFold(path, usual) {
		arguments = append(arguments, "-config", path)
	}
	return arguments, nil
}

// Exit 结束程序。和其他退出方式一样，会恢复系统代理并关闭 TUN。
func (dispatcher *Dispatcher) Exit() {
	dispatcher.logger.Info("exiting, requested on the page")
	dispatcher.stop(errExitRequested)
}
