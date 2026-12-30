package app

import (
	"net"
	"strings"
	"testing"
)

func TestPortWithOccupiedUDPIsNotFree(test *testing.T) {
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	if err := ensurePortIsFree(ports[0]); err != nil {
		test.Fatalf("an allocated port must be free: %v", err)
	}
	connection, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: ports[0]})
	if err != nil {
		test.Fatal(err)
	}
	defer connection.Close()
	if err := ensurePortIsFree(ports[0]); err == nil || !strings.Contains(err.Error(), "listen_port") {
		test.Fatalf("expected the udp conflict to be reported, got %v", err)
	}
}

func TestAllocatedPortsAreNotTakenByOthers(test *testing.T) {
	const firstAutomaticPort = 32768
	issued := make(map[int]bool)
	for range 100 {
		ports, err := allocatePorts(6)
		if err != nil {
			test.Fatal(err)
		}
		for _, port := range ports {
			if port >= firstAutomaticPort {
				test.Fatalf("port %d can be taken by an outgoing connection", port)
			}
			if issued[port] {
				test.Fatalf("port %d was issued twice, a restarting core may still need it", port)
			}
			issued[port] = true
		}
	}
}

func TestListeningProgramIsNoticed(test *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if !isAnswering(port) {
		test.Error("the listening program was not noticed")
	}
	listener.Close()
	if isAnswering(port) {
		test.Error("a closed port was reported as answering")
	}
}
