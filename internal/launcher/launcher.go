package launcher

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
)

const (
	// 客户端升级时会短暂退出，马上启动会占用它正在替换的文件。略小于调用 Revive 的间隔，避免多等一轮
	missingTolerance = 45 * time.Second
	// 反复退出时放慢重试
	restartInterval = 5 * time.Minute
)

// Launcher 在其他代理客户端没有运行时启动它。客户端不随本程序结束。不能并发使用。
type Launcher struct {
	command   string
	arguments []string
	port      int
	// missingSince 为零表示上次检查时客户端在运行
	missingSince time.Time
	restartAfter time.Time

	now                 func() time.Time
	isExecutableRunning func(path string) (bool, error)
	isListening         func(port int) (bool, error)
	start               func(command string, arguments []string) error
}

// New 中的 port 是客户端运行时一定会监听的本机端口。
func New(configured settings.LaunchSettings, port int) *Launcher {
	return &Launcher{
		command:             configured.Command,
		arguments:           configured.Arguments,
		port:                port,
		now:                 time.Now,
		isExecutableRunning: platform.IsExecutableRunning,
		isListening:         isListening,
		start:               startDetached,
	}
}

// Ensure 在客户端没有运行时立即启动它。
func (launcher *Launcher) Ensure() (State, error) {
	isRunning, err := launcher.isRunning()
	if err != nil {
		return StateMissing, err
	}
	if isRunning {
		return StateRunning, nil
	}
	return launcher.launch()
}

// Revive 重新启动中途退出的客户端，需要定期调用。刚发现它退出时只做记录，持续一段时间才启动。
func (launcher *Launcher) Revive() (State, error) {
	isRunning, err := launcher.isRunning()
	if err != nil {
		return StateMissing, err
	}
	if isRunning {
		launcher.missingSince = time.Time{}
		return StateRunning, nil
	}
	now := launcher.now()
	if launcher.missingSince.IsZero() {
		launcher.missingSince = now
	}
	if now.Sub(launcher.missingSince) < missingTolerance || now.Before(launcher.restartAfter) {
		return StateMissing, nil
	}
	return launcher.launch()
}

func (launcher *Launcher) launch() (State, error) {
	launcher.missingSince = time.Time{}
	launcher.restartAfter = launcher.now().Add(restartInterval)
	if err := launcher.start(launcher.command, launcher.arguments); err != nil {
		return StateMissing, err
	}
	return StateStarted, nil
}

// isRunning 除了端口还检查进程，因为客户端刚启动时还没有打开端口。
func (launcher *Launcher) isRunning() (bool, error) {
	isListening, err := launcher.isListening(launcher.port)
	if err != nil || isListening {
		return isListening, err
	}
	isRunning, err := launcher.isExecutableRunning(launcher.command)
	if errors.Is(err, errors.ErrUnsupported) {
		return false, nil
	}
	return isRunning, err
}

func isListening(port int) (bool, error) {
	processes, err := platform.ListeningProcessNames(port)
	if err == nil {
		return len(processes) > 0, nil
	}
	if !errors.Is(err, errors.ErrUnsupported) {
		return false, fmt.Errorf("check port %d: %w", port, err)
	}
	connection, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
	if err != nil {
		return false, nil
	}
	return true, connection.Close()
}
