package platform

import "golang.org/x/sys/windows"

const adapterIncludeGateways = 0x80

// ConnectedAdapters 返回已连接并且有网关的网卡，不包含其他程序创建的虚拟网卡。
func ConnectedAdapters() ([]string, error) {
	var names []string
	err := visitAdapters(adapterSkipUnicast|adapterSkipAnycast|adapterSkipMulticast|adapterSkipDNS|adapterIncludeGateways, func(adapter *windows.IpAdapterAddresses) {
		if adapter.OperStatus == windows.IfOperStatusUp && adapter.IfType != adapterTypeVirtual && adapter.FirstGatewayAddress != nil {
			names = append(names, windows.UTF16PtrToString(adapter.FriendlyName))
		}
	})
	return names, err
}
