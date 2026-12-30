package platform

import (
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 代理客户端的 TUN 普遍使用这个网段，真实网络里没有这样的 DNS 服务器
var tunAddresses = netip.MustParsePrefix("198.18.0.0/15")

type danglingAdapter struct {
	index uint32
	name  string
}

// ResetDanglingDNS 把仍指向其他客户端 TUN 的网卡 DNS 恢复为自动获取，返回处理过的网卡。
// Ninja 关闭 TUN 后就会留下这样的设置，此时域名无法解析。
//
// 需要管理员权限，并且只能在确认其他客户端的 TUN 已经关闭之后调用。
func ResetDanglingDNS() ([]string, error) {
	adapters, err := danglingAdapters()
	if err != nil || len(adapters) == 0 {
		return nil, err
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, fmt.Errorf("locate the system folder: %w", err)
	}
	var names []string
	var problems []error
	for _, adapter := range adapters {
		command := exec.Command(filepath.Join(system, "netsh.exe"), "interface", "ipv4", "set", "dnsservers", "name="+strconv.Itoa(int(adapter.index)), "source=dhcp")
		command.SysProcAttr = BackgroundProcess()
		if output, err := command.CombinedOutput(); err != nil {
			problems = append(problems, fmt.Errorf("reset dns of %s: %w: %s", adapter.name, err, strings.TrimSpace(DecodeConsoleText(output))))
			continue
		}
		names = append(names, adapter.name)
	}
	return names, errors.Join(problems...)
}

func danglingAdapters() ([]danglingAdapter, error) {
	var found []danglingAdapter
	err := visitAdapters(adapterSkipUnicast|adapterSkipAnycast|adapterSkipMulticast, func(adapter *windows.IpAdapterAddresses) {
		if adapter.IfType == adapterTypeVirtual {
			return
		}
		for server := adapter.FirstDnsServerAddress; server != nil; server = server.Next {
			if address, isValid := netip.AddrFromSlice(server.Address.IP()); isValid && tunAddresses.Contains(address.Unmap()) {
				found = append(found, danglingAdapter{index: adapter.IfIndex, name: windows.UTF16PtrToString(adapter.FriendlyName)})
				return
			}
		}
	})
	return found, err
}

func visitAdapters(flags uint32, visit func(adapter *windows.IpAdapterAddresses)) error {
	size := uint32(16 * 1024)
	for range 5 {
		buffer := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET, flags, 0, first, &size)
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			continue
		}
		if err != nil {
			return fmt.Errorf("list adapters: %w", err)
		}
		for adapter := first; adapter != nil; adapter = adapter.Next {
			visit(adapter)
		}
		return nil
	}
	return errors.New("list adapters: the list keeps growing")
}
