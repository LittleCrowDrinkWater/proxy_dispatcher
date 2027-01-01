package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestNinja2UsesGroupOrderAndReloadsKey(test *testing.T) {
	var redirected bool
	controller := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/proxies/PD_NINJA2" {
			redirected = true
			return
		}
		switch request.Header.Get("Authorization") {
		case "Bearer local-key":
			fmt.Fprint(writer, `{"type":"Selector","all":["US 2","日本01"]}`)
		case "Bearer new-key":
			fmt.Fprint(writer, `{"type":"Selector","all":["日本01"]}`)
		case "Bearer redirect":
			http.Redirect(writer, request, "/elsewhere", http.StatusFound)
		default:
			writer.WriteHeader(http.StatusUnauthorized)
		}
	}))
	test.Cleanup(controller.Close)
	ninja, err := newNinja2(controller.URL, test.TempDir())
	if err != nil {
		test.Fatal(err)
	}
	if _, err := ninja.NodePorts(test.Context()); err == nil {
		test.Fatal("missing key accepted")
	}
	for _, key := range []string{"local-key", "new-key", "redirect", "invalid-secret"} {
		if err := os.WriteFile(ninja.keyFile, []byte("\ufeff"+key+"\r\n"), 0600); err != nil {
			test.Fatal(err)
		}
		nodes, err := ninja.NodePorts(test.Context())
		if key == "redirect" || key == "invalid-secret" {
			if err == nil || redirected || strings.Contains(err.Error(), key) {
				test.Fatalf("unexpected controller response: %v", err)
			}
			continue
		}
		if err != nil || len(nodes) == 0 {
			test.Fatalf("missing nodes: %v", err)
		}
		expected := 28652
		if key == "new-key" {
			expected = 28651
		}
		last := nodes[len(nodes)-1]
		if last.Name != "日本01" || last.Port != expected || last.Username != "dispatcher" || last.Password != last.Name {
			test.Errorf("unexpected port mapping %+v", nodes)
		}
	}
}

func TestNinja2RejectsInvalidGroup(test *testing.T) {
	for _, body := range []string{
		`<html>`, `{"type":"Selector","all":[]}`, `{"type":"Selector","all":["a","a"]}`,
		`{"type":"Selector","all":[""]}`, `{"type":"Selector","all":["` + strings.Repeat("超", 86) + `"]}`,
		`{"type":"URLTest","all":["a"]}`, `{"type":"Selector","all":[` + strings.Repeat(`"a",`, 128) + `"b"]}`,
	} {
		controller := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { fmt.Fprint(writer, body) }))
		test.Cleanup(controller.Close)
		ninja, err := newNinja2(controller.URL, test.TempDir())
		if err != nil {
			test.Fatal(err)
		}
		if err := os.WriteFile(ninja.keyFile, []byte("key"), 0600); err != nil {
			test.Fatal(err)
		}
		if _, err := ninja.NodePorts(test.Context()); err == nil {
			test.Errorf("invalid group accepted: %s", body)
		}
	}
}
