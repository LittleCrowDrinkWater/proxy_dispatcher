package app

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

// fakeClient 模拟一个代理客户端，可以在运行中让它悄悄变成直连。
type fakeClient struct {
	name        string
	isBypassing atomic.Bool
	// isLossy 让每两个连接里有一个失败
	isLossy atomic.Bool
	// isSilent 接受连接但不再应答，和节点失效后的 Ninja 一样
	isSilent    atomic.Bool
	connections atomic.Int64
}

func (fake *fakeClient) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	connection, buffer, err := writer.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer connection.Close()
	_, _ = connection.Write([]byte("HTTP/1.1 200 OK\r\n\r\n"))
	if fake.isLossy.Load() && fake.connections.Add(1)%2 == 0 {
		return
	}
	inner, err := http.ReadRequest(buffer.Reader)
	if err != nil {
		return
	}
	if fake.isSilent.Load() {
		_, _ = io.Copy(io.Discard, connection)
		return
	}
	body := fake.name
	switch {
	case inner.URL.Path == "/trace" && fake.isBypassing.Load():
		body = "ip=" + directAddress + "\n"
	case inner.URL.Path == "/trace":
		body = "ip=198.51.100.7\n"
	case inner.URL.Path == "/open" || inner.Host == "screen.test":
	case fake.isBypassing.Load():
		return
	case inner.URL.Path == "/speed":
		body = strings.Repeat("x", 2<<20)
	case inner.URL.Path == "/stream":
		_, _ = fmt.Fprint(connection, "HTTP/1.1 200 OK\r\nContent-Length: 1000000\r\n\r\nstart\n")
		_, _ = io.Copy(io.Discard, connection)
		return
	}
	_, _ = fmt.Fprintf(connection, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
}

func startFakeClient(test *testing.T, name string) (*fakeClient, settings.SourceSettings) {
	test.Helper()
	fake, source, _ := startClosableClient(test, name)
	return fake, source
}

// startClosableClient 另外返回一个函数，调用后端口不再接受连接。
func startClosableClient(test *testing.T, name string) (*fakeClient, settings.SourceSettings, func()) {
	test.Helper()
	fake := &fakeClient{name: name}
	server := httptest.NewServer(fake)
	test.Cleanup(server.CloseClientConnections)
	test.Cleanup(func() { go server.Close() })
	source := settings.SourceSettings{Name: name, Type: settings.SourceTypeLocalProxy, Endpoint: server.URL}
	return fake, source, func() { _ = server.Listener.Close() }
}

func TestSilentBypassTriggersFailoverThenRejection(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	first, firstSource := startFakeClient(test, "first")
	second, secondSource := startFakeClient(test, "second")
	configured.Sources = []settings.SourceSettings{firstSource, secondSource}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"first", "second"}}}
	stop := startDispatcher(test, configured)
	waitUntil(test, "the first client is used", func() bool { return fetch(test, configured, "any.test") == "first" })

	stream := exec.Command("curl", "-s", "-N", "-m", "30", "-x", fmt.Sprintf("http://127.0.0.1:%d", configured.ListenPort), "http://any.test/stream")
	output, err := stream.StdoutPipe()
	if err != nil {
		test.Fatal(err)
	}
	if err := stream.Start(); err != nil {
		test.Fatal(err)
	}
	if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "start\n" {
		test.Fatalf("the long request did not start: %q, error %v", line, err)
	}
	ended := make(chan struct{})
	go func() { _ = stream.Wait(); close(ended) }()

	first.isBypassing.Store(true)
	waitUntil(test, "traffic moves to the second client", func() bool { return fetch(test, configured, "any.test") == "second" })
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		_ = stream.Process.Kill()
		test.Error("the connection through the failed client was not closed")
	}

	stop()
	startDispatcher(test, configured)
	waitUntil(test, "the choice survives a restart", func() bool { return selectedOutlet(configured, "global") == "second" })

	second.isBypassing.Store(true)
	waitUntil(test, "requests are rejected", func() bool { return selectedOutlet(configured, "global") == mihomo.RejectOutlet })
	if answer := fetch(test, configured, "any.test"); strings.Contains(answer, "first") || strings.Contains(answer, "second") {
		test.Errorf("a request reached a failed client: %q", answer)
	}
	first.isBypassing.Store(false)
	waitUntil(test, "the recovered client is used", func() bool { return fetch(test, configured, "any.test") == "first" })
	// 后两条是重启之前的
	expected := []string{"switched from  to first", "rejected from second to ", "restored from  to second", "switched from first to second", "switched from  to first"}
	waitUntil(test, "the status page tells the same story", func() bool {
		snapshot := fetchStatus(test, configured)
		return len(snapshot.Services) == 1 && snapshot.Services[0].Current == "first" && slices.Equal(describeEvents(snapshot.Events), expected)
	})
}

func TestLossyClientIsReplacedAndItsConnectionsSurvive(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	first, firstSource := startFakeClient(test, "first")
	_, secondSource := startFakeClient(test, "second")
	configured.Sources = []settings.SourceSettings{firstSource, secondSource}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"first", "second"}}}
	startDispatcher(test, configured)
	waitUntil(test, "the first client is used", func() bool { return fetch(test, configured, "any.test") == "first" })

	stream := exec.Command("curl", "-s", "-N", "-m", "40", "-x", fmt.Sprintf("http://127.0.0.1:%d", configured.ListenPort), "http://any.test/stream")
	output, err := stream.StdoutPipe()
	if err != nil {
		test.Fatal(err)
	}
	if err := stream.Start(); err != nil {
		test.Fatal(err)
	}
	if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "start\n" {
		test.Fatalf("the long request did not start: %q, error %v", line, err)
	}
	ended := make(chan struct{})
	go func() { _ = stream.Wait(); close(ended) }()
	defer func() { _ = stream.Process.Kill() }()

	first.isLossy.Store(true)
	waitUntil(test, "traffic moves to the second client", func() bool { return selectedOutlet(configured, "global") == "second" })
	select {
	case <-ended:
		test.Error("a connection that still worked was closed")
	case <-time.After(time.Second):
	}
}

// isOperable 用在重新启动之后：mihomo 自己会沿用上次的出口，所以网络恢复比页面可以操作更早。
func isOperable(test *testing.T, configured *settings.Settings) bool {
	test.Helper()
	return fetchStatus(test, configured).Phase != status.PhaseStarting
}

func fetchStatus(test *testing.T, configured *settings.Settings) status.Snapshot {
	test.Helper()
	var snapshot status.Snapshot
	response, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/status", configured.WebPort))
	if err != nil {
		test.Fatal(err)
	}
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(&snapshot); err != nil {
		test.Fatal(err)
	}
	return snapshot
}

func describeEvents(events []status.Event) []string {
	described := make([]string, 0, len(events))
	for _, event := range events {
		described = append(described, fmt.Sprintf("%s from %s to %s", event.Kind, event.From, event.To))
	}
	return described
}

func TestClientStartedLaterIsPickedUp(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	nodePort := startNodePort(test, "japan")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	configured.Sources[0].Client = settings.ClientNinja
	configured.Sources[0].ClientAddress = "http://" + address
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Outlets: []string{"client"}}}
	dispatcher := newTestDispatcher(test, configured)
	if err := dispatcher.prepare(test.Context()); err != nil {
		test.Fatal(err)
	}
	if err := dispatcher.startCore(test.Context()); err != nil {
		test.Fatal(err)
	}
	defer dispatcher.process.Stop(stopGrace)
	if err := dispatcher.loadNodes(test.Context()); err != nil {
		test.Fatal(err)
	}
	if registered := dispatcher.registry.Source("client"); len(registered) != 1 || registered[0].Name != "client/whole_client" {
		test.Fatalf("expected the whole client as one outlet: %v", registered)
	}

	listener, err = net.Listen("tcp", address)
	if err != nil {
		test.Skipf("the port was taken by another process: %v", err)
	}
	api := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(writer, `{"running":true,"endpoints":[{"name":"日本01","port":%d}]}`, nodePort)
	})}
	defer api.Close()
	go func() { _ = api.Serve(listener) }()
	if err := dispatcher.refreshNodes(test.Context()); err != nil {
		test.Fatal(err)
	}
	if registered := dispatcher.registry.Source("client"); len(registered) != 1 || registered[0].Name != "client/日本01" {
		test.Fatalf("the node list was not updated: %v", registered)
	}
}
