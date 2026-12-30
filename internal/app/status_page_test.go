package app

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestRequestInProgressIsAnsweredBeforeRestarting(test *testing.T) {
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured := newStoreSettings()
	configured.WebPort, configured.DataDir = ports[0], test.TempDir()
	ctx, cancel := context.WithCancelCause(test.Context())
	_, stopWeb := NewDispatcher(configured, slog.New(slog.DiscardHandler)).startWeb(ctx)

	connection, err := net.Dial("tcp", localAddress(ports[0]))
	if err != nil {
		test.Fatal(err)
	}
	defer connection.Close()
	// 内容还没有发完，处理它的函数正在等待
	fmt.Fprintf(connection, "PUT /api/preferences HTTP/1.1\r\nHost: %s\r\nContent-Length: 1\r\n\r\n", localAddress(ports[0]))
	time.Sleep(100 * time.Millisecond)
	cancel(errRestartRequested)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		stopWeb()
	}()
	time.Sleep(100 * time.Millisecond)
	fmt.Fprint(connection, "x")
	response, err := http.ReadResponse(bufio.NewReader(connection), nil)
	if err != nil {
		test.Fatalf("the browser did not get an answer: %v", err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		test.Errorf("unexpected status %d", response.StatusCode)
	}
	<-stopped
}
