package app

import (
	"errors"
	"net"
	"net/http"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/web"
)

// startWeb 打开状态页面，返回它的网址和关闭它的函数。页面打不开不影响代理，只记录原因，此时网址为空。
func (dispatcher *Dispatcher) startWeb() (string, func()) {
	port := dispatcher.settings.WebPort
	if port == 0 {
		return "", func() {}
	}
	address := localAddress(port)
	server, err := web.NewServer(port, dispatcher)
	var listener net.Listener
	if err == nil {
		listener, err = net.Listen("tcp", address)
	}
	if err != nil {
		dispatcher.logger.Error("the status page is not available, change web_port if the port is occupied", "address", address, "error", err)
		return "", func() {}
	}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			dispatcher.logger.Error("the status page stopped", "error", err)
		}
	}()
	pageAddress := "http://" + address
	dispatcher.logger.Info("status page", "address", pageAddress)
	return pageAddress, func() { _ = server.Close() }
}

func (dispatcher *Dispatcher) publish(snapshot status.Snapshot) {
	snapshot.ListenPort = dispatcher.settings.ListenPort
	snapshot.StartedAt = dispatcher.startedAt
	snapshot.CoreVersion = dispatcher.coreVersion
	snapshot.ActiveTunSources = dispatcher.activeTunSources()
	snapshot.Sources = dispatcher.describeSources()
	snapshot.IsSourceOrderCustom = len(dispatcher.sourceOrder.order) > 0
	dispatcher.published.Store(&snapshot)
}

func (dispatcher *Dispatcher) describeSources() []status.Source {
	types := make(map[string]settings.SourceType)
	for _, configured := range dispatcher.settings.Sources {
		types[configured.Name] = configured.Type
	}
	var described []status.Source
	for _, name := range dispatcher.sourceOrder.displayed() {
		described = append(described, status.Source{Name: name, Type: string(types[name])})
	}
	return described
}

func (dispatcher *Dispatcher) Snapshot() status.Snapshot {
	snapshot := status.Snapshot{Phase: status.PhaseStarting, ListenPort: dispatcher.settings.ListenPort, StartedAt: dispatcher.startedAt}
	if published := dispatcher.published.Load(); published != nil {
		snapshot = *published
	}
	// 用户和其他程序随时可能改动系统代理或打开自己的 TUN，所以每次都重新读取
	snapshot.SystemProxy = dispatcher.systemProxy.State()
	snapshot.Tun = dispatcher.describeTun()
	return snapshot
}
