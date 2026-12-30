package client

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

type fakeNinja struct {
	running       bool
	tunEnabled    bool
	startFails    bool
	endpoints     string
	modifications []string

	// saved 是上次退出时保存的设置，下面两个计数到零时，内核和节点端口依次自动启动
	saved             string
	kernelStartsAfter int
	portsOpenAfter    int
}

// startAutomatically 模拟启动过程：内核先按设置打开 TUN，自动打开节点端口时又会关掉它。
func (fake *fakeNinja) startAutomatically(path string) {
	if path == "kernel/status" && fake.kernelStartsAfter > 0 {
		if fake.kernelStartsAfter--; fake.kernelStartsAfter == 0 {
			fake.tunEnabled = strings.Contains(fake.saved, `"tun_mode":true`)
		}
	}
	if path == "connector/status" && fake.portsOpenAfter > 0 {
		if fake.portsOpenAfter--; fake.portsOpenAfter == 0 {
			fake.running, fake.tunEnabled = true, false
		}
	}
}

func (fake *fakeNinja) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	path := strings.TrimPrefix(request.URL.Path, "/api/")
	if request.Method == http.MethodPost {
		fake.modifications = append(fake.modifications, path)
	}
	fake.startAutomatically(path)
	switch path {
	case "config":
		_, _ = io.WriteString(writer, fake.saved)
	case "kernel/status":
		fmt.Fprintf(writer, `{"running":%t}`, fake.kernelStartsAfter == 0)
	case "kernel/stop":
	case "connector/status":
		fmt.Fprintf(writer, `{"running":%t,"endpoints":%s}`, fake.running, cmp.Or(fake.endpoints, "[]"))
	case "tun/status":
		fmt.Fprintf(writer, `{"tun_enabled":%t}`, fake.tunEnabled)
	case "connector/start":
		if fake.startFails {
			writer.WriteHeader(http.StatusInternalServerError)
			return
		}
		fake.running, fake.tunEnabled = true, false
	case "tun/enable":
		fake.tunEnabled = true
	default:
		writer.WriteHeader(http.StatusNotFound)
	}
}

func TestNinjaNodePorts(test *testing.T) {
	const twoNodes = `[{"name":"日本01","port":10001},{"name":"日本01","port":10002}]`
	cases := map[string]struct {
		fake          fakeNinja
		readOnly      bool
		names         []string
		modifications []string
		tunEnabled    bool
	}{
		"already running":        {fakeNinja{running: true, tunEnabled: true, endpoints: twoNodes}, false, []string{"日本01", "日本01 (10002)"}, nil, true},
		"started, tun restored":  {fakeNinja{tunEnabled: true, endpoints: twoNodes}, false, []string{"日本01", "日本01 (10002)"}, []string{"connector/start", "tun/enable"}, true},
		"started, tun stays off": {fakeNinja{endpoints: twoNodes}, false, []string{"日本01", "日本01 (10002)"}, []string{"connector/start"}, false},
		"read only":              {fakeNinja{tunEnabled: true, endpoints: twoNodes}, true, nil, nil, true},
		"start fails":            {fakeNinja{tunEnabled: true, startFails: true, endpoints: twoNodes}, false, nil, []string{"connector/start"}, true},
		"no nodes":               {fakeNinja{running: true, endpoints: `[]`}, false, nil, nil, false},
		"changed format":         {fakeNinja{running: true, endpoints: `[{"title":"日本01"}]`}, false, nil, nil, false},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			fake := testCase.fake
			server := httptest.NewServer(&fake)
			defer server.Close()
			ports, err := NewNinja(server.URL, testCase.readOnly).NodePorts(test.Context())
			if (err == nil) != (testCase.names != nil) {
				test.Fatalf("unexpected error: %v", err)
			}
			var names []string
			for _, port := range ports {
				names = append(names, port.Name)
			}
			if !slices.Equal(names, testCase.names) || !slices.Equal(fake.modifications, testCase.modifications) || fake.tunEnabled != testCase.tunEnabled {
				test.Errorf("unexpected result: names %v, modifications %v, tun %t", names, fake.modifications, fake.tunEnabled)
			}
		})
	}
}

func TestLaunchedNinjaReturnsToItsSavedState(test *testing.T) {
	const everything = `{"auto_start_kernel":true,"tun_mode":true,"connector_enabled":true}`
	cases := map[string]struct {
		fake          fakeNinja
		modifications []string
		tunEnabled    bool
	}{
		"tun turned off by the node ports": {fakeNinja{saved: everything, kernelStartsAfter: 3, portsOpenAfter: 3}, []string{"tun/enable"}, true},
		"node ports were off":              {fakeNinja{saved: `{"auto_start_kernel":true,"tun_mode":true}`, kernelStartsAfter: 2}, nil, true},
		"tun was off":                      {fakeNinja{saved: `{"auto_start_kernel":true,"connector_enabled":true}`, kernelStartsAfter: 2, portsOpenAfter: 2}, nil, false},
		"kernel is started by hand":        {fakeNinja{saved: `{"tun_mode":true}`, kernelStartsAfter: 1000}, nil, false},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fake := testCase.fake
			server := httptest.NewServer(&fake)
			defer server.Close()
			ctx, cancel := context.WithTimeout(test.Context(), 10*time.Second)
			defer cancel()
			if err := NewNinja(server.URL, false).WaitReady(ctx); err != nil {
				test.Fatal(err)
			}
			if !slices.Equal(fake.modifications, testCase.modifications) || fake.tunEnabled != testCase.tunEnabled {
				test.Errorf("unexpected result: modifications %v, tun %t", fake.modifications, fake.tunEnabled)
			}
		})
	}
}

func TestWaitingForNinjaEndsInTime(test *testing.T) {
	fake := fakeNinja{saved: `{"auto_start_kernel":true}`, kernelStartsAfter: 1000}
	server := httptest.NewServer(&fake)
	defer server.Close()
	ctx, cancel := context.WithTimeout(test.Context(), 500*time.Millisecond)
	defer cancel()
	if err := NewNinja(server.URL, false).WaitReady(ctx); !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "kernel") {
		test.Errorf("the error must say what is missing, got %v", err)
	}
}

func TestEndingTheSessionStopsTheKernel(test *testing.T) {
	var fake fakeNinja
	server := httptest.NewServer(&fake)
	defer server.Close()
	if err := NewNinja(server.URL, false).EndSession(test.Context()); err != nil || !slices.Equal(fake.modifications, []string{"kernel/stop"}) {
		test.Errorf("unexpected modifications %v, error %v", fake.modifications, err)
	}
}
