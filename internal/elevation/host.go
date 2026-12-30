package elevation

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/platform"
)

const (
	pingPath = "/ping"
	waitPath = "/wait"
	stopPath = "/stop"

	answerTimeout = 3 * time.Second
)

// host 在提权的进程里运行 mihomo，按主程序的要求结束它。主程序退出后它继续运行，网络不会中断。
type host struct {
	secret  string
	process *mihomo.Process
}

// RunHost 启动 mihomo 并等它退出。corePath 必须位于普通权限不能改动的目录，否则任何程序都能借它获得管理员权限。
func RunHost(corePath, dataDir string, logger *slog.Logger) error {
	request, err := loadRequest(dataDir)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", request.address())
	if err != nil {
		return fmt.Errorf("open the control port: %w", err)
	}
	defer listener.Close()
	// 主程序放弃启动时先删除参数，再要求宿主停止。端口打开之前它的要求送不到，所以这里要再确认一次，
	// 否则会留下一个没人能结束的内核
	if current, err := loadRequest(dataDir); err != nil || current != request {
		return fmt.Errorf("the request was withdrawn: %w", errors.Join(err, context.Canceled))
	}
	if err := platform.EndChildrenWithThisProcess(); err != nil {
		return err
	}
	options := mihomo.NewProcessOptions(corePath, dataDir)
	options.IsHidden = true
	process, err := mihomo.StartProcess(options)
	if err != nil {
		return err
	}
	running := &host{secret: request.Secret, process: process}
	server := &http.Server{Handler: running.routes(), ReadHeaderTimeout: answerTimeout}
	go func() { _ = server.Serve(listener) }()
	logger.Info("core started", "address", request.address())
	<-process.Done()
	logger.Info("core exited", "reason", process.ExitError())
	ctx, cancel := context.WithTimeout(context.Background(), answerTimeout)
	defer cancel()
	return server.Shutdown(ctx)
}

func (running *host) routes() http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("GET "+pingPath, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	})
	routes.HandleFunc("GET "+waitPath, func(writer http.ResponseWriter, request *http.Request) {
		select {
		case <-running.process.Done():
			writer.WriteHeader(http.StatusNoContent)
		case <-request.Context().Done():
		}
	})
	routes.HandleFunc("POST "+stopPath, func(writer http.ResponseWriter, _ *http.Request) {
		// 宿主没有控制台，发不了退出信号。强制结束后虚拟网卡和路由由系统自动清除
		running.process.Stop(0)
		writer.WriteHeader(http.StatusNoContent)
	})
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if subtle.ConstantTimeCompare([]byte(request.Header.Get("Authorization")), []byte("Bearer "+running.secret)) != 1 {
			http.Error(writer, "forbidden", http.StatusForbidden)
			return
		}
		routes.ServeHTTP(writer, request)
	})
}
