package app

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"proxy_dispatcher/internal/settings"
)

// startNodePort 模拟客户端为单个节点开放的 SOCKS5 端口，应答内容带有节点名称。
func startNodePort(test *testing.T, node string) int {
	test.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { listener.Close() })
	go serveNode(listener, node)
	return listener.Addr().(*net.TCPAddr).Port
}

func serveNode(listener net.Listener, node string) {
	for {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		go answerThroughNode(connection, node)
	}
}

func answerThroughNode(connection net.Conn, node string) {
	defer connection.Close()
	reader := bufio.NewReader(connection)
	greeting := make([]byte, 2)
	if _, err := io.ReadFull(reader, greeting); err != nil {
		return
	}
	_, _ = reader.Discard(int(greeting[1]))
	_, _ = connection.Write([]byte{5, 0})
	header := make([]byte, 5)
	if _, err := io.ReadFull(reader, header); err != nil || header[3] != 3 {
		return
	}
	_, _ = reader.Discard(int(header[4]) + 2)
	_, _ = connection.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	if _, err := http.ReadRequest(reader); err != nil {
		return
	}
	_, _ = fmt.Fprintf(connection, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(node), node)
}

func TestTrafficUsesTheChosenClientNode(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	first, second := startNodePort(test, "korea"), startNodePort(test, "japan")
	api := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(writer, `{"running":true,"endpoints":[{"name":"剩余流量","port":1},{"name":"韩国01","port":%d},{"name":"日本01","port":%d}]}`, first, second)
	}))
	test.Cleanup(api.Close)
	configured.Sources[0].Endpoint = fmt.Sprintf("socks5://127.0.0.1:%d", first)
	configured.Sources[0].Client = settings.ClientNinja
	configured.Sources[0].ClientAddress = api.URL
	configured.Sources[0].Exclude = "剩余"
	configured.Services = []settings.ServiceSettings{
		{Name: "japan", Match: []string{"japan.test"}, Outlets: []string{"client:日本"}},
		{Name: "global", Match: []string{settings.DefaultMatch}, Outlets: []string{"client"}},
	}
	startDispatcher(test, configured)
	waitUntil(test, "the named node is used", func() bool { return fetch(test, configured, "www.japan.test") == "japan" })
	waitUntil(test, "a node that is not a notice is used", func() bool {
		return slices.Contains([]string{"korea", "japan"}, fetch(test, configured, "other.test"))
	})
}
