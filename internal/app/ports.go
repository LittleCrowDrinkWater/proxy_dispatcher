package app

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"strconv"
	"sync"
	"time"
)

// 只从这一段里选端口，避开系统自动分配的范围（Windows 从 49152 开始，Linux 从 32768 开始）。
// 端口选好之后、内核打开它之前是空闲的，落在自动分配的范围里就可能被其他程序的连接占用。
// Windows 为 Hyper-V 和 WSL 成段预留的 UDP 端口也在那个范围里。
const (
	firstLocalPort = 20000
	localPortCount = 12000

	maxPortAttempts = 1000
	answerWait      = 200 * time.Millisecond
)

// issuedPorts 记录分配过的端口，不会再次分配。内核重新启动的间隙里它的端口是空闲的，
// 如果这时又分给宿主进程，新的内核就打不开控制接口。
var issuedPorts sync.Map

func allocatePorts(count int) ([]int, error) {
	ports := make([]int, 0, count)
	for range maxPortAttempts {
		if len(ports) == count {
			return ports, nil
		}
		port := firstLocalPort + rand.IntN(localPortCount)
		if isAnswering(port) || ensurePortIsFree(port) != nil {
			continue
		}
		if _, isIssued := issuedPorts.LoadOrStore(port, struct{}{}); !isIssued {
			ports = append(ports, port)
		}
	}
	return nil, errors.New("allocate local port: no port is free for both tcp and udp")
}

// isAnswering 找出在所有地址上监听的程序。Windows 仍然允许在 127.0.0.1 上打开同一个端口，只尝试监听发现不了它。
func isAnswering(port int) bool {
	connection, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), answerWait)
	if err != nil {
		return false
	}
	_ = connection.Close()
	return true
}

// ensurePortIsFree 同时检查 TCP 和 UDP。Windows 会为 Hyper-V 和 WSL 随机预留 UDP 端口，
// mihomo 遇到这种端口时入口不会打开，但进程照常运行，不返回错误。
func ensurePortIsFree(port int) error {
	if err := ensureTCPIsFree(port); err != nil {
		return fmt.Errorf("listen_port %d is not available: %w", port, err)
	}
	if err := ensureUDPIsFree(port); err != nil {
		return fmt.Errorf("listen_port %d is not available, it may be reserved by Windows, choose another one: %w", port, err)
	}
	return nil
}

func ensureTCPIsFree(port int) error {
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	return listener.Close()
}

func ensureUDPIsFree(port int) error {
	connection, err := net.ListenPacket("udp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	return connection.Close()
}
