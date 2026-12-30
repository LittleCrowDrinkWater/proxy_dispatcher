package platform

import "net"

func AdapterIsUp(name string) bool {
	adapter, err := net.InterfaceByName(name)
	return err == nil && adapter.Flags&net.FlagUp != 0
}
