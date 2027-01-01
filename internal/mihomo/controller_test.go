package mihomo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestControllerSendsSecretAndEscapesNames(test *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer secret" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		var payload map[string]string
		_ = json.NewDecoder(request.Body).Decode(&payload)
		if request.Method != http.MethodPut || request.URL.EscapedPath() != "/proxies/a%2Fb" || payload["name"] != "airport/日本 01" {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	test.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	if err := NewController(server.URL, "secret").SelectOutlet(test.Context(), "a/b", "airport/日本 01"); err != nil {
		test.Fatal(err)
	}
	err := NewController(server.URL, "wrong").SelectOutlet(test.Context(), "a/b", "airport/日本 01")
	if err == nil || !strings.Contains(err.Error(), "401") {
		test.Fatalf("expected an authorization error, got %v", err)
	}
}

func TestProviderNodesSkipsGroupsAndKeepsOrder(test *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`{"providers":{"service_global":{"vehicleType":"Compatible","proxies":[{"name":"REJECT"}]},
			"airport":{"vehicleType":"File","proxies":[{"name":"airport/b","type":"Trojan"},{"name":"airport/a","type":"Vmess"}]}}}`))
	}))
	defer server.Close()
	nodes, err := NewController(server.URL, "").ProviderNodes(test.Context())
	if err != nil {
		test.Fatal(err)
	}
	if len(nodes) != 1 || len(nodes["airport"]) != 2 || nodes["airport"][0].Name != "airport/b" {
		test.Fatalf("unexpected nodes: %v", nodes)
	}
}

func TestConnectionsAndRulesNameTheirService(test *testing.T) {
	answers := map[string]string{
		"/connections": `{"connections":[
			{"id":"1","metadata":{"network":"tcp","host":"claude.ai","destinationPort":"443","inboundName":"DEFAULT-MIXED"},"chains":["airport/a","service_claude"],"rule":"DomainSuffix","rulePayload":"claude.ai"},
			{"id":"2","metadata":{"destinationIP":"192.0.2.1","inboundName":"DEFAULT-MIXED"},"chains":["DIRECT"],"rule":"GeoIP","rulePayload":"cn"},
			{"id":"3","metadata":{"host":"www.youtube.com","inboundName":"probe_listener_2"},"chains":["ninja","probe_slot_2"]},
			{"id":"4","metadata":{"type":"Inner","destinationIP":"8.8.8.8"},"chains":["ninja","service_global"]}]}`,
		"/dns/query": `{"Status":0,"Answer":[{"data":"\"ns\" \"192.0.2.53\""},{"data":"\"ip\" \"192.0.2.7\""}]}`,
		"/rules": `{"rules":[{"type":"GeoIP","payload":"cn","proxy":"DIRECT","extra":{"hitCount":0,"hitAt":"1970-01-01T08:00:00+08:00"}},
			{"type":"Match","payload":"","proxy":"service_global","extra":{"hitCount":2,"hitAt":"2026-12-29T15:37:56+08:00"}}]}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(answers[request.URL.Path]))
	}))
	defer server.Close()
	controller := NewController(server.URL, "")
	connections, err := controller.Connections(test.Context())
	if err != nil || len(connections) != 4 {
		test.Fatalf("unexpected connections %+v, error %v", connections, err)
	}
	expected := []struct {
		service, outlet, target string
		isProbe                 bool
	}{{"claude", "airport/a", "claude.ai", false}, {"", "direct", "192.0.2.1", false}, {"", "ninja", "www.youtube.com", true}, {"global", "ninja", "8.8.8.8", false}}
	for i, connection := range connections {
		service, outletName := connection.Route()
		if service != expected[i].service || outletName != expected[i].outlet || connection.Metadata.Target() != expected[i].target || connection.IsProbe() != expected[i].isProbe {
			test.Errorf("connection %s: got %q, %q, %q", connection.ID, service, outletName, connection.Metadata.Target())
		}
		if connection.IsInternal() != (connection.ID == "4") {
			test.Errorf("connection %s: it is not clear who opened it", connection.ID)
		}
	}
	if text, err := controller.QueryText(test.Context(), "example.com"); err != nil || text != "\"ns\" \"192.0.2.53\"\n\"ip\" \"192.0.2.7\"" {
		test.Errorf("unexpected records %q, error %v", text, err)
	}
	rules, err := controller.Rules(test.Context())
	if err != nil || len(rules) != 2 || rules[0].Service() != "" || rules[1].Service() != "global" || rules[1].Usage.HitCount != 2 {
		test.Fatalf("unexpected rules %+v, error %v", rules, err)
	}
}

func TestWatchingEndsWithTheStream(test *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("{\"up\":1,\"down\":2,\"upTotal\":3,\"downTotal\":4}\n{\"up\":5}\n"))
	}))
	defer server.Close()
	var samples []TrafficSample
	err := NewController(server.URL, "").WatchTraffic(test.Context(), func(sample TrafficSample) { samples = append(samples, sample) })
	if err == nil {
		test.Error("the caller must know that it has to reconnect")
	}
	if len(samples) != 2 || samples[0] != (TrafficSample{Upload: 1, Download: 2, UploadTotal: 3, DownloadTotal: 4}) || samples[1].Upload != 5 {
		test.Errorf("unexpected samples %+v", samples)
	}
}
