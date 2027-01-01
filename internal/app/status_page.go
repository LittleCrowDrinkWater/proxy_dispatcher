package app

import (
	"context"
	"errors"
	"net"
	"net/http"

	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/web"
)

// startWeb 打开状态页面，返回它的网址和关闭它的函数。页面打不开不影响代理，只记录原因，此时网址为空。
func (dispatcher *Dispatcher) startWeb(ctx context.Context) (string, func()) {
	if dispatcher.settings.WebPort == 0 {
		return "", func() {}
	}
	listener, err := dispatcher.listenForPage()
	var server *http.Server
	if err == nil {
		dispatcher.pagePort = listener.Addr().(*net.TCPAddr).Port
		server, err = web.NewServer(dispatcher.pagePort, dispatcher)
	}
	if err != nil {
		dispatcher.logger.Error("the status page is not available", "error", err)
		return "", func() {}
	}
	address := localAddress(dispatcher.pagePort)
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			dispatcher.logger.Error("the status page stopped", "error", err)
		}
	}()
	pageAddress := "http://" + address
	dispatcher.logger.Info("status page", "address", pageAddress)
	if err := web.RecordPage(dispatcher.settings.DataDir, pageAddress, dispatcher.startedAt); err != nil {
		dispatcher.logger.Warn("starting the program again will not find this page", "error", err)
	}
	return pageAddress, func() {
		web.ForgetPage(dispatcher.settings.DataDir)
		if cause := context.Cause(ctx); errors.Is(cause, errRestartRequested) || errors.Is(cause, errExitRequested) {
			graceContext, cancel := context.WithTimeout(context.Background(), answerGrace)
			defer cancel()
			_ = server.Shutdown(graceContext)
		}
		_ = server.Close()
	}
}

// listenForPage 在端口被占用时临时换一个：用户要靠这个页面才能改端口。
func (dispatcher *Dispatcher) listenForPage() (net.Listener, error) {
	port := dispatcher.settings.WebPort
	listener, err := net.Listen("tcp", localAddress(port))
	if err == nil {
		return listener, nil
	}
	dispatcher.pageConflict = describeConflict(port)
	dispatcher.logger.Error("web_port is not available, using another port for now", "port", port, "error", err)
	ports, err := allocatePorts(1)
	if err != nil {
		return nil, err
	}
	return net.Listen("tcp", localAddress(ports[0]))
}

func (dispatcher *Dispatcher) publish(snapshot status.Snapshot) {
	snapshot.ListenPort = dispatcher.settings.ListenPort
	snapshot.StartedAt = dispatcher.startedAt
	snapshot.CoreVersion = dispatcher.coreVersion
	snapshot.ActiveTunSources = dispatcher.activeTunSources()
	snapshot.Sources = dispatcher.describeSources()
	snapshot.RemovedServices = dispatcher.services.removed()
	snapshot.IsSourceOrderCustom = len(dispatcher.sourceOrder.order) > 0
	dispatcher.published.Store(&snapshot)
	if err := dispatcher.events.save(snapshot.Events); err != nil {
		dispatcher.logger.Warn("the switch records will not survive a restart", "error", err)
	}
}

func (dispatcher *Dispatcher) Snapshot() status.Snapshot {
	snapshot := status.Snapshot{Phase: status.PhaseStarting, ListenPort: dispatcher.settings.ListenPort, StartedAt: dispatcher.startedAt}
	if published := dispatcher.published.Load(); published != nil {
		snapshot = *published
	}
	snapshot.Version = dispatcher.installation.Version
	// 用户和其他程序随时可能改动系统代理或打开自己的 TUN，所以每次都重新读取
	snapshot.SystemProxy = dispatcher.systemProxy.State()
	snapshot.ListenPortConflict, snapshot.PageConflict = dispatcher.listenConflict.Load(), dispatcher.pageConflict
	snapshot.Tun = dispatcher.describeTun()
	snapshot.Speeds = dispatcher.speeds.current()
	return snapshot
}
