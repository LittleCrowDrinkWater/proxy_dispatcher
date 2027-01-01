package probe

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"
)

func TestVisitReportsAnswerAndConnection(test *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		// Windows 的时钟精度约为半毫秒，应答太快会测成零
		time.Sleep(5 * time.Millisecond)
		if request.URL.Path == tracePath {
			_, _ = writer.Write([]byte("ip=198.51.100.7\nloc=sg\n"))
			return
		}
		if request.Method != http.MethodHead {
			test.Errorf("the body of %s is not needed", request.URL)
		}
		writer.WriteHeader(http.StatusForbidden)
	}))
	defer site.Close()
	proxy, remotePorts := startTunnel(test, site.Listener.Addr().String())
	cases := map[string]Answer{
		"http://claude.test" + tracePath: {StatusCode: http.StatusOK, Region: "SG", Address: "198.51.100.7"},
		"http://github.test/":            {StatusCode: http.StatusForbidden},
	}
	for address, expected := range cases {
		var inspected string
		answer, err := Visit(test.Context(), portOf(test, "http://"+proxy), parse(test, address), func(localPort string) { inspected = localPort })
		if err != nil {
			test.Fatal(err)
		}
		if answer.Duration <= 0 {
			test.Error("the duration is missing")
		}
		answer.Duration = 0
		if answer != expected {
			test.Errorf("%s: expected %+v, got %+v", address, expected, answer)
		}
		if expected := <-remotePorts; inspected != expected {
			test.Errorf("expected the connection from port %q, got %q", expected, inspected)
		}
	}
}

func TestVisitFailsWithoutInspecting(test *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	defer silent.Close()
	ctx, cancel := context.WithTimeout(test.Context(), 100*time.Millisecond)
	defer cancel()
	_, err = Visit(ctx, portOf(test, "http://"+silent.Addr().String()), parse(test, "https://blocked.test/"), func(string) { test.Error("there is no answer to inspect") })
	if err == nil {
		test.Error("expected an error")
	}
}

// startTunnel 模拟只接受域名的 SOCKS5 代理，把全部连接转到 target，并报告每条连接的来源端口。
func startTunnel(test *testing.T, target string) (address string, remotePorts chan string) {
	test.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { listener.Close() })
	remotePorts = make(chan string, 4)
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			_, port, _ := net.SplitHostPort(connection.RemoteAddr().String())
			remotePorts <- port
			go forward(connection, target)
		}
	}()
	return listener.Addr().String(), remotePorts
}

func forward(connection net.Conn, target string) {
	defer connection.Close()
	greeting := make([]byte, 3)
	if _, err := io.ReadFull(connection, greeting); err != nil {
		return
	}
	_, _ = connection.Write([]byte{5, 0})
	header := make([]byte, 5)
	if _, err := io.ReadFull(connection, header); err != nil || header[3] != 3 {
		return
	}
	if _, err := io.ReadFull(connection, make([]byte, int(header[4])+2)); err != nil {
		return
	}
	_, _ = connection.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	upstream, err := net.Dial("tcp", target)
	if err != nil {
		return
	}
	defer upstream.Close()
	go func() { _, _ = io.Copy(upstream, connection) }()
	_, _ = io.Copy(connection, upstream)
}

func parse(test *testing.T, address string) *url.URL {
	test.Helper()
	parsed, err := url.Parse(address)
	if err != nil {
		test.Fatal(err)
	}
	return parsed
}

func portOf(test *testing.T, address string) int {
	test.Helper()
	port, err := strconv.Atoi(parse(test, address).Port())
	if err != nil {
		test.Fatal(err)
	}
	return port
}
