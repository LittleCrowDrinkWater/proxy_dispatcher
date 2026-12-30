package source

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
)

const (
	firstNodes  = "proxies:\n  - {name: 日本01, type: trojan, server: a.example, port: 443, password: x}\n"
	secondNodes = "proxies:\n  - {name: 日本02, type: trojan, server: a.example, port: 443, password: x}\n"
)

// fakeAirport 是测试用的订阅服务器，内容和状态随时可以改变。
type fakeAirport struct {
	content  atomic.Pointer[string]
	status   atomic.Int32
	requests atomic.Int32
	client   atomic.Pointer[string]
}

func startAirport(test *testing.T, content string) (*fakeAirport, string) {
	test.Helper()
	airport := &fakeAirport{}
	airport.answer(http.StatusOK, content)
	server := httptest.NewServer(airport)
	test.Cleanup(server.Close)
	return airport, server.URL + "/sub?token=secret"
}

func (airport *fakeAirport) answer(status int, content string) {
	airport.status.Store(int32(status))
	airport.content.Store(&content)
}

func (airport *fakeAirport) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	airport.requests.Add(1)
	airport.client.Store(new(request.UserAgent()))
	writer.Header().Set("Subscription-Userinfo", "upload=1073741824; download=2147483648; total=1.073741824e+11; expire=1830268800")
	writer.WriteHeader(int(airport.status.Load()))
	_, _ = writer.Write([]byte(*airport.content.Load()))
}

func newRemote(test *testing.T, dataDir, address string) *SubscriptionSource {
	test.Helper()
	return newSubscriptionSource(settings.SourceSettings{Name: "airport", Type: settings.SourceTypeSubscription, URL: address}, Options{DataDir: dataDir})
}

func storedNodes(test *testing.T, dataDir string) string {
	test.Helper()
	content, err := os.ReadFile(nodeFile(dataDir, "airport"))
	if err != nil {
		test.Fatal(err)
	}
	return string(content)
}

func TestNodeListsAreRecognized(test *testing.T) {
	links := "trojan://password@example.com:443#a\nss://YWVz@example.com:8388#b\n"
	cases := map[string]struct {
		content  string
		expected bool
	}{
		"clash":              {firstNodes, true},
		"links":              {links, true},
		"encoded":            {base64.StdEncoding.EncodeToString([]byte(links)), true},
		"encoded for urls":   {base64.RawURLEncoding.EncodeToString([]byte(links + "vless://??>>@a:1")), true},
		"http proxy":         {"https://user:password@example.com:443#a", true},
		"no nodes":           {"proxies: []\n", false},
		"only a website":     {"https://example.com/login\n", false},
		"web page":           {"<!DOCTYPE html>\n<a href=\"https://example.com\">login</a>", false},
		"message":            {"subscription expired", false},
		"error in json":      {`{"message":"token is invalid"}`, false},
		"empty":              {"", false},
		"encoded message":    {base64.StdEncoding.EncodeToString([]byte("subscription expired")), false},
		"clash without node": {"mode: rule\nrules: [\"MATCH,DIRECT\"]\n", false},
	}
	for name, testCase := range cases {
		if hasNodes([]byte(testCase.content)) != testCase.expected {
			test.Errorf("%s: expected %t", name, testCase.expected)
		}
	}
}

func TestUsageIsReadWhenProvided(test *testing.T) {
	usage := parseUsage("upload=1; Download=2 ;total=1e3; expire=1830268800")
	if usage == nil || usage.UsedBytes != 3 || usage.TotalBytes != 1000 || usage.ExpiresAt.Unix() != 1830268800 {
		test.Errorf("unexpected usage %+v", usage)
	}
	if usage := parseUsage("upload=0; download=5; total=; expire="); usage == nil || usage.UsedBytes != 5 || usage.TotalBytes != 0 || !usage.ExpiresAt.IsZero() {
		test.Errorf("unexpected usage %+v", usage)
	}
	for _, header := range []string{"", "unlimited", "upload=-1", "total=1e40"} {
		if usage := parseUsage(header); usage != nil {
			test.Errorf("%q: unexpected usage %+v", header, usage)
		}
	}
}

func TestDownloadedNodesSurviveARestartWithoutTheServer(test *testing.T) {
	airport, address := startAirport(test, firstNodes)
	dataDir := test.TempDir()
	first := newRemote(test, dataDir, address)
	contribution, err := first.Prepare(test.Context())
	if err != nil || contribution.Provider["type"] != "file" || len(contribution.Warnings) != 0 || storedNodes(test, dataDir) != firstNodes {
		test.Fatalf("unexpected contribution %+v, %v", contribution, err)
	}
	if client := *airport.client.Load(); client != subscriptionClient {
		test.Errorf("the server saw %q", client)
	}

	again := newRemote(test, dataDir, address)
	if _, err := again.Prepare(test.Context()); err != nil || airport.requests.Load() != 1 {
		test.Errorf("starting again must not wait for the server: %d requests, %v", airport.requests.Load(), err)
	}
	if details := again.Details(); details.Usage == nil || details.Usage.UsedBytes != 3<<30 || details.UpdatedAt.IsZero() || details.Failure != nil {
		test.Errorf("unexpected details %+v", details)
	}
	record, _ := os.ReadFile(recordFile(dataDir, "airport"))
	if strings.Contains(string(record), "secret") {
		test.Errorf("the record contains the address: %s", record)
	}

	airport.answer(http.StatusOK, secondNodes)
	moved := newRemote(test, dataDir, address+"&moved=1")
	if _, err := moved.Prepare(test.Context()); err != nil || storedNodes(test, dataDir) != secondNodes {
		test.Errorf("nodes of the former address are still used: %v", err)
	}
}

func TestFailedDownloadDoesNotStopTheProgram(test *testing.T) {
	airport, address := startAirport(test, "<html>expired</html>")
	dataDir := test.TempDir()
	remote := newRemote(test, dataDir, address)
	contribution, err := remote.Prepare(test.Context())
	if err != nil || len(contribution.Warnings) != 1 || !errors.Is(remote.Details().Failure, settings.ProblemNoNodes) || storedNodes(test, dataDir) != string(emptyNodeList) {
		test.Fatalf("unexpected contribution %+v, %v", contribution, err)
	}
	airport.answer(http.StatusOK, firstNodes)
	now := time.Now().Add(emptyRetryInterval + time.Second)
	remote.now = func() time.Time { return now }
	if !refreshUntilDownloaded(test, remote) || storedNodes(test, dataDir) != firstNodes || remote.Details().Failure != nil {
		test.Errorf("the nodes were not downloaded later: %+v", remote.Details())
	}
}

// refreshUntilDownloaded 等后台的下载完成，返回节点列表是否有变化。
func refreshUntilDownloaded(test *testing.T, remote *SubscriptionSource) bool {
	test.Helper()
	if hasChanged, err := remote.Refresh(test.Context()); hasChanged || err != nil || !remote.isDownloading {
		test.Fatalf("the download did not start in the background: %t, %v", hasChanged, err)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		hasChanged, err := remote.Refresh(test.Context())
		if err != nil {
			test.Logf("refresh failed: %v", err)
		}
		if !remote.isDownloading {
			return hasChanged
		}
	}
	test.Fatal("the download did not finish")
	return false
}

func TestSubscriptionIsUpdatedEveryDay(test *testing.T) {
	airport, address := startAirport(test, firstNodes)
	dataDir := test.TempDir()
	remote := newRemote(test, dataDir, address)
	now := time.Now()
	remote.now = func() time.Time { return now }
	if _, err := remote.Prepare(test.Context()); err != nil {
		test.Fatal(err)
	}
	airport.answer(http.StatusForbidden, "blocked")
	now = now.Add(updateInterval - time.Minute)
	if hasChanged, err := remote.Refresh(test.Context()); hasChanged || err != nil || remote.isDownloading {
		test.Errorf("the subscription was updated too early: %t, %v", hasChanged, err)
	}
	now = now.Add(time.Minute)
	if refreshUntilDownloaded(test, remote) || storedNodes(test, dataDir) != firstNodes {
		test.Error("a refused download replaced the nodes")
	}
	details := remote.Details()
	if !errors.Is(details.Failure, settings.ProblemServerRefused) || !strings.Contains(details.Failure.Error(), "403") || details.Usage == nil {
		test.Errorf("unexpected details %+v", details)
	}
	if hasChanged, err := remote.Refresh(test.Context()); hasChanged || err != nil || remote.isDownloading {
		test.Error("a failed download was repeated at once")
	}
	airport.answer(http.StatusOK, secondNodes)
	now = now.Add(retryInterval)
	if !refreshUntilDownloaded(test, remote) || storedNodes(test, dataDir) != secondNodes || remote.Details().Failure != nil {
		test.Errorf("the nodes were not updated: %+v", remote.Details())
	}
}

func TestDownloadFallsBackToTheEntrance(test *testing.T) {
	_, address := startAirport(test, firstNodes)
	parsed, err := url.Parse(address)
	if err != nil {
		test.Fatal(err)
	}
	proxied := &atomic.Int32{}
	entrance := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		proxied.Add(1)
		if request.URL.Host != "blocked.test" {
			test.Errorf("unexpected request to %s", request.URL.Host)
		}
		request.URL.Host = parsed.Host
		response, err := http.Get(request.URL.String())
		if err != nil {
			test.Error(err)
			return
		}
		defer response.Body.Close()
		content := make([]byte, 4096)
		length, _ := response.Body.Read(content)
		_, _ = writer.Write(content[:length])
	}))
	defer entrance.Close()
	through := downloader{entrance: entrance.Listener.Addr().String()}
	if content, err := through.download(test.Context(), "http://blocked.test/sub?token=secret"); err != nil || string(content.Nodes) != firstNodes {
		test.Errorf("unexpected content %q, %v", content.Nodes, err)
	}
	if _, err := through.download(test.Context(), address); err != nil || proxied.Load() != 1 {
		test.Errorf("a reachable server must be used directly: %d requests through the proxy, %v", proxied.Load(), err)
	}
}

func TestDownloadProblemsDoNotRevealTheAddress(test *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	closed := listener.Addr().String()
	listener.Close()
	airport, address := startAirport(test, "")
	refused := func(status int, content string) string { airport.answer(status, content); return address }
	cases := []struct {
		address  func() string
		expected error
	}{
		{func() string { return "http://" + closed + "/sub?token=secret" }, settings.ProblemServerUnreachable},
		{func() string { return "http://secret.invalid/sub?token=secret" }, settings.ProblemServerUnreachable},
		{func() string { return refused(http.StatusNotFound, "secret") }, settings.ProblemServerRefused},
		{func() string { return refused(http.StatusOK, "secret") }, settings.ProblemNoNodes},
		{func() string { return refused(http.StatusOK, firstNodes+strings.Repeat("#", downloadLimit)) }, settings.ProblemNoNodes},
	}
	for i, testCase := range cases {
		_, err := downloader{entrance: closed}.download(test.Context(), testCase.address())
		if !errors.Is(err, testCase.expected) || strings.Contains(fmt.Sprintf("%+v", err), "secret") {
			test.Errorf("case %d: expected %v, got %v", i, testCase.expected, err)
		}
	}
}

func TestChangedFileIsReadAgain(test *testing.T) {
	path, dataDir := filepath.Join(test.TempDir(), "clash.yaml"), test.TempDir()
	write := func(content string) {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			test.Fatal(err)
		}
	}
	write(firstNodes)
	local := newSubscriptionSource(settings.SourceSettings{Name: "airport", Type: settings.SourceTypeSubscription, Path: path}, Options{DataDir: dataDir})
	if _, err := local.Prepare(test.Context()); err != nil {
		test.Fatal(err)
	}
	refresh := func(description string, expected bool, problem error, nodes string) {
		test.Helper()
		if hasChanged, err := local.Refresh(test.Context()); hasChanged != expected || !errors.Is(err, problem) || storedNodes(test, dataDir) != nodes {
			test.Errorf("%s: changed %t, error %v", description, hasChanged, err)
		}
	}
	refresh("same file", false, nil, firstNodes)
	write(secondNodes)
	refresh("changed file", true, nil, secondNodes)
	write("proxies: []\n")
	refresh("file without nodes", false, settings.ProblemNoNodes, secondNodes)
	refresh("a known problem is reported once", false, nil, secondNodes)
	if err := os.Remove(path); err != nil {
		test.Fatal(err)
	}
	refresh("missing file", false, settings.ProblemFileUnreadable, secondNodes)

	restarted := newSubscriptionSource(local.configured, Options{DataDir: dataDir})
	if contribution, err := restarted.Prepare(test.Context()); err != nil || len(contribution.Warnings) != 1 || storedNodes(test, dataDir) != secondNodes {
		test.Errorf("the saved nodes were not used: %+v, %v", contribution, err)
	}
	write(secondNodes)
	if hasChanged, err := restarted.Refresh(test.Context()); hasChanged || err != nil || restarted.Details().Failure != nil {
		test.Errorf("the problem is solved: changed %t, error %v, failure %v", hasChanged, err, restarted.Details().Failure)
	}
}

func TestCheckingDoesNotTouchSavedNodes(test *testing.T) {
	airport, address := startAirport(test, firstNodes)
	dataDir := test.TempDir()
	remote := newSubscriptionSource(settings.SourceSettings{Name: "airport", URL: address}, Options{DataDir: dataDir, ReadOnly: true})
	if _, err := remote.Prepare(test.Context()); err != nil || airport.requests.Load() != 0 {
		test.Errorf("checking must not download: %d requests, %v", airport.requests.Load(), err)
	}
	missing := newSubscriptionSource(settings.SourceSettings{Name: "airport", Path: filepath.Join(dataDir, "missing.yaml")}, Options{DataDir: dataDir, ReadOnly: true})
	if _, err := missing.Prepare(test.Context()); !errors.Is(err, settings.ProblemFileUnreadable) {
		test.Errorf("a wrong path must be reported, got %v", err)
	}
	if entries, err := os.ReadDir(dataDir); err != nil || len(entries) != 0 {
		test.Errorf("checking wrote files: %v, %v", entries, err)
	}
}
