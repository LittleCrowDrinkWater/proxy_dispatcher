package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"proxy_dispatcher/internal/status"
)

func TestRunningPageIsFoundOnlyWhileItIsOurs(test *testing.T) {
	dataDir, startedAt := test.TempDir(), time.Now()
	page := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(writer).Encode(status.Snapshot{StartedAt: startedAt})
	}))
	defer page.Close()
	expect := func(situation string, expected bool) {
		test.Helper()
		if address, isRunning := FindPage(test.Context(), dataDir); isRunning != expected || expected && address != page.URL {
			test.Errorf("%s: got %q, %t", situation, address, isRunning)
		}
	}
	expect("nothing recorded", false)
	if err := RecordPage(dataDir, page.URL, startedAt); err != nil {
		test.Fatal(err)
	}
	expect("running", true)
	if err := RecordPage(dataDir, page.URL, startedAt.Add(-time.Hour)); err != nil {
		test.Fatal(err)
	}
	expect("another program uses the port now", false)
	if err := RecordPage(dataDir, page.URL, startedAt); err != nil {
		test.Fatal(err)
	}
	ForgetPage(dataDir)
	expect("exited", false)
	if err := RecordPage(dataDir, page.URL, startedAt); err != nil {
		test.Fatal(err)
	}
	page.Close()
	expect("ended without cleaning up", false)
}
