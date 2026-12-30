package platform

import (
	"fmt"

	"golang.org/x/sys/windows"
)

const (
	adapterTypeVirtual = 53

	adapterSkipUnicast   = 0x01
	adapterSkipAnycast   = 0x02
	adapterSkipMulticast = 0x04
	adapterSkipDNS       = 0x08
)

// FindDefaultAdapter 按路由表查询，不产生网络流量。没有网络连接时返回错误。
func FindDefaultAdapter() (DefaultAdapter, error) {
	var index uint32
	if err := windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: [4]byte{1, 1, 1, 1}}, &index); err != nil {
		return DefaultAdapter{}, fmt.Errorf("find the default route: %w", err)
	}
	var found DefaultAdapter
	err := visitAdapters(adapterSkipUnicast|adapterSkipAnycast|adapterSkipMulticast|adapterSkipDNS, func(adapter *windows.IpAdapterAddresses) {
		if adapter.IfIndex == index {
			found = DefaultAdapter{Name: windows.UTF16PtrToString(adapter.FriendlyName), IsVirtual: adapter.IfType == adapterTypeVirtual}
		}
	})
	if err == nil && found.Name == "" {
		err = fmt.Errorf("adapter %d is not listed", index)
	}
	return found, err
}
