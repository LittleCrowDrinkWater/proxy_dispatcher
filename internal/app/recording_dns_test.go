package app

import (
	"net"
	"slices"
	"strings"
	"sync"
	"testing"

	"proxy_dispatcher/internal/mihomo/databasetest"
)

// resolverDomain 是一个国内域名，查询它会得到查询者的地址。
const resolverDomain = "whoami." + databasetest.DomesticDomain

// recordingDNS 是本机的 DNS 服务器，记录收到的域名。除了 resolverDomain，其他域名都回答不存在。
type recordingDNS struct {
	address string
	mutex   sync.Mutex
	names   []string
}

func startRecordingDNS(test *testing.T) *recordingDNS {
	test.Helper()
	connection, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { connection.Close() })
	server := &recordingDNS{address: connection.LocalAddr().String()}
	go func() {
		buffer := make([]byte, 1500)
		for {
			length, client, err := connection.ReadFrom(buffer)
			if err != nil {
				return
			}
			if length > 12 {
				_, _ = connection.WriteTo(server.answer(buffer[:length]), client)
			}
		}
	}()
	return server
}

func (server *recordingDNS) answer(query []byte) []byte {
	var labels []string
	end := 12
	for query[end] != 0 {
		next := end + 1 + int(query[end])
		labels = append(labels, string(query[end+1:next]))
		end = next
	}
	// 问题以一个零和四个字节的类型结尾，后面的附加内容不用理会
	question := query[12 : end+5]
	name := strings.Join(labels, ".")
	server.mutex.Lock()
	server.names = append(server.names, name)
	server.mutex.Unlock()
	if name != resolverDomain {
		return append([]byte{query[0], query[1], 0x81, 0x83, 0, 1, 0, 0, 0, 0, 0, 0}, question...)
	}
	content := "\x02ip\x0b" + "203.0.113.1"
	reply := append([]byte{query[0], query[1], 0x81, 0x80, 0, 1, 0, 1, 0, 0, 0, 0}, question...)
	reply = append(reply, 0xc0, 12, 0, 16, 0, 1, 0, 0, 0, 1, 0, byte(len(content)))
	return append(reply, content...)
}

func (server *recordingDNS) hasSeen(name string) bool {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return slices.Contains(server.names, name)
}
