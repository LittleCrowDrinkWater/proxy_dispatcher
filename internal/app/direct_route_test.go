package app

import (
	"net"
	"slices"
	"testing"

	"proxy_dispatcher/internal/settings"
)

// 回环网卡总是启用的，用来代替其他客户端的虚拟网卡。
func TestOtherTunsOnlyMatterWhenDirectIsNotBound(test *testing.T) {
	adapters, err := net.Interfaces()
	if err != nil {
		test.Fatal(err)
	}
	position := slices.IndexFunc(adapters, func(adapter net.Interface) bool {
		return adapter.Flags&net.FlagLoopback != 0 && adapter.Flags&net.FlagUp != 0
	})
	if position < 0 {
		test.Skip("no active loopback adapter")
	}
	configured := &settings.Settings{Sources: []settings.SourceSettings{{Name: "ninja", TunAdapter: adapters[position].Name}}}
	dispatcher := &Dispatcher{settings: configured}
	if active := dispatcher.activeTunSources(); !slices.Equal(active, []string{"ninja"}) || dispatcher.isDirectReallyDirect() {
		test.Errorf("the tun intercepts direct traffic, got %v", active)
	}
	configured.InterfaceName = "WLAN"
	if active := dispatcher.activeTunSources(); len(active) != 0 || !dispatcher.isDirectReallyDirect() {
		test.Errorf("direct traffic is bound to an adapter, got %v", active)
	}
}
