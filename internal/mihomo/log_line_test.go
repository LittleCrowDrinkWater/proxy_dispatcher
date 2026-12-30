package mihomo

import "testing"

func TestFailedService(test *testing.T) {
	const failure = " (match Match/) 127.0.0.1:1 --> example.com:443 error: dial tcp 192.0.2.1:443: i/o timeout"
	cases := map[string]struct {
		line     LogLine
		expected string
	}{
		"service":           {LogLine{"warning", "[TCP] dial service_global" + failure}, "global"},
		"datagram":          {LogLine{"warning", "[UDP] dial service_my_site" + failure}, "my_site"},
		"probe":             {LogLine{"warning", "[TCP] dial probe_slot_5 127.0.0.1:1 --> example.com:443 error: timeout"}, ""},
		"direct rule":       {LogLine{"warning", "[TCP] dial DIRECT" + failure}, ""},
		"successful":        {LogLine{"info", "[TCP] 127.0.0.1:1 --> example.com:443 match Match using service_global[node]"}, ""},
		"unrelated warning": {LogLine{"warning", "[TUN] default interface changed by monitor"}, ""},
	}
	for name, testCase := range cases {
		if actual := testCase.line.FailedService(); actual != testCase.expected {
			test.Errorf("%s: expected %q, got %q", name, testCase.expected, actual)
		}
	}
}
