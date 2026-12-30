package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/settings"
)

const simulatedHostRole = "simulated_host"

var errHostIsBroken = errors.New("the simulated host is broken")

// simulatedHost 用普通权限运行宿主，并去掉配置里的 TUN，所以不会创建虚拟网卡，也不影响这台电脑的网络。
type simulatedHost struct {
	configured *settings.Settings
	launches   atomic.Int32
	isBroken   atomic.Bool
	refusal    error
}

func (host *simulatedHost) IsSupported() bool { return true }

func (host *simulatedHost) IsUsable() bool { return true }

func (host *simulatedHost) Ensure(context.Context) error { return host.refusal }

func (host *simulatedHost) Launch(context.Context) error {
	if host.isBroken.Load() {
		return errHostIsBroken
	}
	path := mihomo.NewProcessOptions(host.configured.Core.Path, host.configured.DataDir).ConfigPath
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	const enabled = "\ntun:\n    auto-detect-interface: true\n    auto-route: true\n"
	if !strings.Contains(string(content), enabled) {
		return errors.New("the configuration does not turn on the tun")
	}
	section := strings.SplitN(string(content), "\ntun:\n", 2)
	section[1] = strings.Replace(section[1], "    enable: true\n", "    enable: false\n", 1)
	if err := os.WriteFile(path, []byte(strings.Join(section, "\ntun:\n")), 0o600); err != nil {
		return err
	}
	host.launches.Add(1)
	return exec.Command(os.Args[0], simulatedHostRole, host.configured.Core.Path, host.configured.DataDir).Start()
}
