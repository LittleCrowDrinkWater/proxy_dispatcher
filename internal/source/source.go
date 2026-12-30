package source

import (
	"context"
	"fmt"

	"proxy_dispatcher/internal/client"
	"proxy_dispatcher/internal/launcher"
	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
)

type Source interface {
	Name() string
	Prepare(ctx context.Context) (Contribution, error)
}

func New(configured settings.SourceSettings, options Options) (Source, error) {
	switch configured.Type {
	case settings.SourceTypeSubscription:
		return &SubscriptionSource{configured: configured, dataDir: options.DataDir}, nil
	case settings.SourceTypeLocalProxy:
		local := &LocalProxySource{
			configured:      configured,
			dataDir:         options.DataDir,
			directIsBound:   options.DirectIsBound,
			listProcesses:   platform.ListeningProcessNames,
			adapterIsActive: platform.AdapterIsUp,
			logger:          options.Logger,
		}
		if configured.Client != "" {
			controlled, err := client.New(configured.Client, configured.ClientAddress, options.ReadOnly)
			if err != nil {
				return nil, fmt.Errorf("source %q: %w", configured.Name, err)
			}
			local.client = controlled
		}
		if configured.Launch.Command != "" && !options.ReadOnly {
			port, err := launchPort(configured)
			if err != nil {
				return nil, fmt.Errorf("source %q: %w", configured.Name, err)
			}
			local.launcher = launcher.New(configured.Launch, port)
		}
		return local, nil
	default:
		return nil, fmt.Errorf("source %q: unknown type %q", configured.Name, configured.Type)
	}
}

// launchPort 返回用来判断客户端是否在运行的端口。有接口时必须看接口的端口：
// Ninja 的代理端口由系统服务启动的内核监听，后台程序退出之后仍然开着。
func launchPort(configured settings.SourceSettings) (int, error) {
	address := configured.Endpoint
	if configured.Client != "" {
		address = configured.ClientAddress
	}
	endpoint, err := settings.ParseEndpoint(address)
	return endpoint.Port, err
}
