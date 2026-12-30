package app

import (
	"slices"
	"testing"
	"time"

	"proxy_dispatcher/internal/mihomo"
)

func TestStalledServices(test *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	connect := func(host string, age time.Duration, upload, download int64) mihomo.Connection {
		return mihomo.Connection{
			Metadata: mihomo.ConnectionMetadata{Network: "tcp", Host: host},
			Upload:   upload, Download: download, Start: now.Add(-age), Chains: []string{"node", mihomo.ServiceGroupName("global")},
		}
	}
	silent := connect("a.test", 5*time.Second, 500, 0)
	datagram := connect("b.test", 5*time.Second, 500, 0)
	datagram.Metadata.Network = "udp"
	unmatched := connect("b.test", 5*time.Second, 500, 0)
	unmatched.Chains = []string{"DIRECT"}
	cases := map[string]struct {
		other    mihomo.Connection
		expected bool
	}{
		"two sites":           {connect("b.test", 5*time.Second, 500, 0), true},
		"the same site twice": {silent, false},
		"answered":            {connect("b.test", 5*time.Second, 500, 1), false},
		"nothing sent":        {connect("b.test", 5*time.Second, 0, 0), false},
		"just opened":         {connect("b.test", time.Second, 500, 0), false},
		"long ago":            {connect("b.test", time.Hour, 500, 0), false},
		"datagrams":           {datagram, false},
		"another rule":        {unmatched, false},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			stalled := stalledServices([]mihomo.Connection{silent, testCase.other}, now)
			if slices.Equal(stalled, []string{"global"}) != testCase.expected || len(stalled) > 1 {
				test.Errorf("unexpected services %v", stalled)
			}
		})
	}
}
