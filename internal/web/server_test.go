package web

import (
	"errors"
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

const localHost = "127.0.0.1:17901"

func send(test *testing.T, backend Backend, request *http.Request) *httptest.ResponseRecorder {
	test.Helper()
	server, err := NewServer(17901, backend)
	if err != nil {
		test.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	server.Handler.ServeHTTP(recorder, request)
	return recorder
}

func TestReading(test *testing.T) {
	// 模拟注册表里的类型被其他软件改错的电脑
	for _, extension := range []string{".js", ".css", ".svg", ".html"} {
		if err := mime.AddExtensionType(extension, "text/plain"); err != nil {
			test.Fatal(err)
		}
	}
	cases := map[string]struct {
		host, path, contentType string
		err                     error
		expected                int
		body                    string
	}{
		"page":             {localHost, "/", "text/html", nil, http.StatusOK, "<!DOCTYPE html>"},
		"script":           {"localhost:17901", "/app.js", "text/javascript", nil, http.StatusOK, "import"},
		"script in folder": {localHost, "/vendor/htm_preact.js", "text/javascript", nil, http.StatusOK, "export"},
		"style":            {localHost, "/style.css", "text/css", nil, http.StatusOK, "{"},
		"icon":             {localHost, "/icon.svg", "image/svg+xml", nil, http.StatusOK, "<svg"},
		"missing script":   {localHost, "/missing.js", "text/plain", nil, http.StatusNotFound, ""},
		"status":           {localHost, "/api/status", "application/json", nil, http.StatusOK, `"listen_port":17900`},
		"traffic":          {localHost, "/api/traffic", "application/json", nil, http.StatusOK, `{"samples":[],"upload_total":0,"download_total":42}`},
		"connections":      {localHost, "/api/connections", "application/json", nil, http.StatusOK, `"service":"global","outlet":"ninja"`},
		"rules":            {localHost, "/api/rules", "application/json", nil, http.StatusOK, `"kind":"Match"`},
		"page rules":       {localHost, "/api/page_rules", "application/json", nil, http.StatusOK, `"value":"example.com","action":"direct"`},
		"service settings": {localHost, "/api/service_settings", "application/json", nil, http.StatusOK, `"name":"global","policy":"sticky"`},
		"preferences":      {localHost, "/api/preferences", "application/json", nil, http.StatusOK, `"listen_port":17950`},
		"program":          {localHost, "/api/program", "application/json", nil, http.StatusOK, `"version":"v1.2.0","is_updatable":false`},
		"logs":             {localHost, "/api/logs?after=7", "application/json", nil, http.StatusOK, "[]"},
		"not ready":        {localHost, "/api/connections", "text/plain", status.ErrNotReady, http.StatusServiceUnavailable, ""},
		"core failure":     {localHost, "/api/rules", "text/plain", errors.New("core failure"), http.StatusInternalServerError, ""},
		"foreign domain":   {"attacker.example:17901", "/api/connections", "text/plain", nil, http.StatusForbidden, ""},
		"missing file":     {localHost, "/missing", "text/plain", nil, http.StatusNotFound, ""},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			request := httptest.NewRequest(http.MethodGet, testCase.path, nil)
			request.Host = testCase.host
			backend := &fakeBackend{err: testCase.err}
			recorder := send(test, backend, request)
			if recorder.Code != testCase.expected || !strings.HasPrefix(recorder.Header().Get("Content-Type"), testCase.contentType) {
				test.Fatalf("unexpected answer %d of type %q", recorder.Code, recorder.Header().Get("Content-Type"))
			}
			if recorder.Code != http.StatusOK {
				return
			}
			if !strings.Contains(recorder.Body.String(), testCase.body) {
				test.Errorf("expected %q in %q", testCase.body, recorder.Body)
			}
			if !strings.Contains(recorder.Header().Get("Content-Security-Policy"), "default-src 'none'") {
				test.Error("the content security policy is missing")
			}
			if name == "logs" && strings.Join(backend.calls, "") != "logs after 7" {
				test.Errorf("unexpected calls %q", backend.calls)
			}
		})
	}
}

func TestChanging(test *testing.T) {
	const outletPath, body = "/api/services/my%20service/outlet", `{"outlet":"airport/日本 01"}`
	sameOrigin := map[string]string{"Origin": "http://" + localHost}
	crossSite := map[string]string{"Sec-Fetch-Site": "cross-site"}
	cases := map[string]struct {
		method, host, path, body string
		header                   map[string]string
		err                      error
		expected                 int
		call                     string
	}{
		"select":                         {http.MethodPut, localHost, outletPath, body, sameOrigin, nil, http.StatusNoContent, "select my service airport/日本 01"},
		"release":                        {http.MethodDelete, localHost, outletPath, "", nil, nil, http.StatusNoContent, "release my service"},
		"other website":                  {http.MethodPut, localHost, outletPath, body, map[string]string{"Origin": "https://attacker.example"}, nil, http.StatusForbidden, ""},
		"cross-site fetch":               {http.MethodDelete, localHost, outletPath, "", crossSite, nil, http.StatusForbidden, ""},
		"rebound domain":                 {http.MethodPut, "attacker.example:17901", outletPath, body, map[string]string{"Origin": "http://attacker.example:17901", "Sec-Fetch-Site": "same-origin"}, nil, http.StatusForbidden, ""},
		"form submission":                {http.MethodPost, localHost, outletPath, body, nil, nil, http.StatusMethodNotAllowed, ""},
		"malformed request":              {http.MethodPut, localHost, outletPath, "outlet", nil, nil, http.StatusBadRequest, ""},
		"oversized request":              {http.MethodPut, localHost, outletPath, `{"outlet":"` + strings.Repeat("a", requestLimit) + `"}`, nil, nil, http.StatusBadRequest, ""},
		"unknown service":                {http.MethodDelete, localHost, outletPath, "", nil, status.ErrUnknownService, http.StatusNotFound, "release my service"},
		"not a candidate":                {http.MethodPut, localHost, outletPath, body, nil, status.ErrOutletNotAllowed, http.StatusConflict, "select my service airport/日本 01"},
		"unsupported region":             {http.MethodPut, localHost, outletPath, body, nil, status.ErrRegionUnsupported, http.StatusUnavailableForLegalReasons, "select my service airport/日本 01"},
		"not ready":                      {http.MethodDelete, localHost, outletPath, "", nil, status.ErrNotReady, http.StatusServiceUnavailable, "release my service"},
		"core failure":                   {http.MethodDelete, localHost, outletPath, "", nil, errors.New("core failure"), http.StatusInternalServerError, "release my service"},
		"close one":                      {http.MethodDelete, localHost, "/api/connections/a-1", "", sameOrigin, nil, http.StatusNoContent, "close a-1"},
		"close everything":               {http.MethodDelete, localHost, "/api/connections", "", sameOrigin, nil, http.StatusNoContent, "close everything"},
		"close from another site":        {http.MethodDelete, localHost, "/api/connections", "", crossSite, nil, http.StatusForbidden, ""},
		"source order":                   {http.MethodPut, localHost, "/api/source_order", `{"sources":["ninja","airport"]}`, sameOrigin, nil, http.StatusNoContent, "order ninja airport"},
		"reset source order":             {http.MethodPut, localHost, "/api/source_order", `{"sources":[]}`, sameOrigin, nil, http.StatusNoContent, "order "},
		"outdated source order":          {http.MethodPut, localHost, "/api/source_order", `{"sources":["old"]}`, sameOrigin, status.ErrSourcesChanged, http.StatusConflict, "order old"},
		"source order from another site": {http.MethodPut, localHost, "/api/source_order", `{"sources":["ninja"]}`, crossSite, nil, http.StatusForbidden, ""},
		"add a source":                   {http.MethodPut, localHost, "/api/sources/airport", `{"kind":"address","value":"https://a.com","services":["global","claude"]}`, sameOrigin, nil, http.StatusNoContent, "add source airport address https://a.com for global claude"},
		"source without nodes":           {http.MethodPut, localHost, "/api/sources/airport", `{"kind":"links","value":"a"}`, sameOrigin, settings.ProblemNoNodes, http.StatusUnprocessableEntity, "add source airport links a for "},
		"source from another site":       {http.MethodPut, localHost, "/api/sources/airport", `{"kind":"address","value":"https://a.com"}`, crossSite, nil, http.StatusForbidden, ""},
		"change a source":                {http.MethodPut, localHost, "/api/sources/airport/value", `{"value":"https://b.com"}`, sameOrigin, nil, http.StatusNoContent, "change source airport to https://b.com"},
		"update a source":                {http.MethodPost, localHost, "/api/sources/airport/update", "", sameOrigin, nil, http.StatusNoContent, "update source airport"},
		"update by a link":               {http.MethodGet, localHost, "/api/sources/airport/update", "", crossSite, nil, http.StatusNotFound, ""},
		"measure the speed":              {http.MethodPost, localHost, "/api/speed", `{"outlet":"airport/a b"}`, sameOrigin, nil, http.StatusNoContent, "measure airport/a b"},
		"speed is not known":             {http.MethodPost, localHost, "/api/speed", `{"outlet":"a"}`, sameOrigin, status.ErrSpeedUnknown, http.StatusBadGateway, "measure a"},
		"speed of a missing outlet":      {http.MethodPost, localHost, "/api/speed", `{"outlet":"a"}`, sameOrigin, status.ErrUnknownOutlet, http.StatusNotFound, "measure a"},
		"speed from another site":        {http.MethodPost, localHost, "/api/speed", `{"outlet":"a"}`, crossSite, nil, http.StatusForbidden, ""},
		"delete a source":                {http.MethodDelete, localHost, "/api/sources/airport", "", sameOrigin, nil, http.StatusNoContent, "delete source airport"},
		"delete source elsewhere":        {http.MethodDelete, localHost, "/api/sources/airport", "", crossSite, nil, http.StatusForbidden, ""},
		"autostart on":                   {http.MethodPut, localHost, "/api/autostart", `{"is_on":true}`, sameOrigin, nil, http.StatusNoContent, "autostart true"},
		"autostart off":                  {http.MethodPut, localHost, "/api/autostart", `{"is_on":false}`, sameOrigin, nil, http.StatusNoContent, "autostart false"},
		"autostart from another site":    {http.MethodPut, localHost, "/api/autostart", `{"is_on":true}`, crossSite, nil, http.StatusForbidden, ""},
		"protect browsers":               {http.MethodPut, localHost, "/api/browser_protection", `{"is_on":true}`, sameOrigin, nil, http.StatusNoContent, "browser protection true"},
		"browser rights refused":         {http.MethodPut, localHost, "/api/browser_protection", `{"is_on":false}`, sameOrigin, status.ErrElevationRefused, http.StatusForbidden, "browser protection false"},
		"protection from another site":   {http.MethodPut, localHost, "/api/browser_protection", `{"is_on":false}`, crossSite, nil, http.StatusForbidden, ""},
		"check privacy":                  {http.MethodPost, localHost, "/api/privacy_check", "", sameOrigin, nil, http.StatusOK, "check privacy"},
		"privacy by a link":              {http.MethodGet, localHost, "/api/privacy_check", "", crossSite, nil, http.StatusNotFound, ""},
		"privacy from another site":      {http.MethodPost, localHost, "/api/privacy_check", "", crossSite, nil, http.StatusForbidden, ""},
		"describe addresses":             {http.MethodPost, localHost, "/api/address_regions", `{"addresses":["192.0.2.1"]}`, sameOrigin, nil, http.StatusOK, "describe 192.0.2.1"},
		"describe something else":        {http.MethodPost, localHost, "/api/address_regions", `{"addresses":["a"]}`, sameOrigin, status.ErrInvalidAddress, http.StatusBadRequest, "describe a"},
		"export":                         {http.MethodPost, localHost, "/api/configuration_export", `{"valid_hours":24}`, sameOrigin, nil, http.StatusOK, "export for 24h0m0s"},
		"export by a link":               {http.MethodGet, localHost, "/api/configuration_export", "", crossSite, nil, http.StatusNotFound, ""},
		"export from another site":       {http.MethodPost, localHost, "/api/configuration_export", `{"valid_hours":24}`, crossSite, nil, http.StatusForbidden, ""},
		"import":                         {http.MethodPost, localHost, "/api/configuration_import", `{"format":"a"}`, sameOrigin, nil, http.StatusOK, "import a"},
		"large import":                   {http.MethodPost, localHost, "/api/configuration_import", `{"format":"a","config":"` + strings.Repeat("a", 2*requestLimit) + `"}`, sameOrigin, nil, http.StatusOK, "import a"},
		"import something else":          {http.MethodPost, localHost, "/api/configuration_import", "text", sameOrigin, nil, http.StatusUnprocessableEntity, ""},
		"expired import":                 {http.MethodPost, localHost, "/api/configuration_import", "{}", sameOrigin, settings.ProblemTransferExpired, http.StatusUnprocessableEntity, "import "},
		"import from another site":       {http.MethodPost, localHost, "/api/configuration_import", "{}", crossSite, nil, http.StatusForbidden, ""},
		"latest release":                 {http.MethodPost, localHost, "/api/latest_release", "", sameOrigin, nil, http.StatusOK, "look for a new version"},
		"latest release by a link":       {http.MethodGet, localHost, "/api/latest_release", "", crossSite, nil, http.StatusNotFound, ""},
		"update":                         {http.MethodPost, localHost, "/api/update", `{"version":"v1.3.0"}`, sameOrigin, nil, http.StatusNoContent, "update to v1.3.0"},
		"impossible update":              {http.MethodPost, localHost, "/api/update", `{"version":"v1.0.0"}`, sameOrigin, status.UpdateProblemNotNewer, http.StatusUnprocessableEntity, "update to v1.0.0"},
		"update from another site":       {http.MethodPost, localHost, "/api/update", `{"version":"v1.3.0"}`, crossSite, nil, http.StatusForbidden, ""},
		"exit":                           {http.MethodPost, localHost, "/api/exit", "", sameOrigin, nil, http.StatusNoContent, "exit"},
		"exit from another site":         {http.MethodPost, localHost, "/api/exit", "", crossSite, nil, http.StatusForbidden, ""},
		"system proxy on":                {http.MethodPut, localHost, "/api/system_proxy", `{"is_on":true}`, sameOrigin, nil, http.StatusNoContent, "system proxy true"},
		"system proxy off":               {http.MethodPut, localHost, "/api/system_proxy", `{"is_on":false}`, sameOrigin, nil, http.StatusNoContent, "system proxy false"},
		"managed system proxy":           {http.MethodPut, localHost, "/api/system_proxy", `{"is_on":true}`, sameOrigin, status.ErrSystemProxyManaged, http.StatusLocked, "system proxy true"},
		"system proxy from another site": {http.MethodPut, localHost, "/api/system_proxy", `{"is_on":true}`, crossSite, nil, http.StatusForbidden, ""},
		"tun on":                         {http.MethodPut, localHost, "/api/tun", `{"is_on":true}`, sameOrigin, nil, http.StatusNoContent, "tun true"},
		"another tun is active":          {http.MethodPut, localHost, "/api/tun", `{"is_on":true}`, sameOrigin, status.ErrTunConflict, http.StatusConflict, "tun true"},
		"administrator rights refused":   {http.MethodPut, localHost, "/api/tun", `{"is_on":true}`, sameOrigin, status.ErrElevationRefused, http.StatusForbidden, "tun true"},
		"tun from another site":          {http.MethodPut, localHost, "/api/tun", `{"is_on":true}`, crossSite, nil, http.StatusForbidden, ""},
		"save a page rule":               {http.MethodPut, localHost, "/api/page_rules", `{"kind":"site","value":"a.com","action":"service","service":"global"}`, sameOrigin, nil, http.StatusNoContent, "save site a.com to service global"},
		"unusable page rule":             {http.MethodPut, localHost, "/api/page_rules", `{"kind":"site","value":"com","action":"block"}`, sameOrigin, routing.ProblemSiteInvalid, http.StatusUnprocessableEntity, "save site com to block "},
		"page rule from another site":    {http.MethodPut, localHost, "/api/page_rules", `{"kind":"site","value":"a.com","action":"block"}`, crossSite, nil, http.StatusForbidden, ""},
		"delete a network":               {http.MethodDelete, localHost, "/api/page_rules/network/8.8.0.0%2F16", "", sameOrigin, nil, http.StatusNoContent, "delete network 8.8.0.0/16"},
		"delete a program":               {http.MethodDelete, localHost, "/api/page_rules/program/Some%20App.exe", "", sameOrigin, nil, http.StatusNoContent, "delete program Some App.exe"},
		"delete every page rule":         {http.MethodDelete, localHost, "/api/page_rules", "", sameOrigin, nil, http.StatusNoContent, "delete every rule"},
		"delete from another site":       {http.MethodDelete, localHost, "/api/page_rules", "", crossSite, nil, http.StatusForbidden, ""},
		"change a service":               {http.MethodPut, localHost, "/api/services/my%20service/settings", `{"policy":"sticky","scope":{"direct":"never"}}`, sameOrigin, nil, http.StatusNoContent, `change my service to "sticky" with scope true`},
		"restore a service":              {http.MethodPut, localHost, "/api/services/global/settings", "{}", sameOrigin, nil, http.StatusNoContent, `change global to "" with scope false`},
		"unusable settings":              {http.MethodPut, localHost, "/api/services/global/settings", "{}", sameOrigin, scope.ProblemNothingAutomatic, http.StatusUnprocessableEntity, `change global to "" with scope false`},
		"settings from another site":     {http.MethodPut, localHost, "/api/services/global/settings", "{}", crossSite, nil, http.StatusForbidden, ""},
		"add a service":                  {http.MethodPut, localHost, "/api/services/video", "", sameOrigin, nil, http.StatusNoContent, "add video"},
		"rename a service":               {http.MethodPut, localHost, "/api/services/video/name", `{"name":"music"}`, sameOrigin, nil, http.StatusNoContent, "rename video to music"},
		"rename to a used name":          {http.MethodPut, localHost, "/api/services/video/name", `{"name":"global"}`, sameOrigin, scope.ProblemNameTaken, http.StatusUnprocessableEntity, "rename video to global"},
		"rename from another site":       {http.MethodPut, localHost, "/api/services/video/name", `{"name":"music"}`, crossSite, nil, http.StatusForbidden, ""},
		"delete a service":               {http.MethodDelete, localHost, "/api/services/video", "", sameOrigin, nil, http.StatusNoContent, "remove video"},
		"add from another site":          {http.MethodPut, localHost, "/api/services/video", "", crossSite, nil, http.StatusForbidden, ""},
		"save settings":                  {http.MethodPut, localHost, "/api/preferences", `{"listen_port":18000,"web_port":18001}`, sameOrigin, nil, http.StatusNoContent, "ports 18000 and 18001"},
		"occupied port":                  {http.MethodPut, localHost, "/api/preferences", `{"listen_port":80}`, sameOrigin, settings.ProblemListenPortTaken, http.StatusUnprocessableEntity, "ports 80 and 0"},
		"save from another site":         {http.MethodPut, localHost, "/api/preferences", `{"listen_port":18000}`, crossSite, nil, http.StatusForbidden, ""},
		"reset settings":                 {http.MethodDelete, localHost, "/api/preferences", "", sameOrigin, nil, http.StatusNoContent, "reset settings"},
		"check":                          {http.MethodPost, localHost, "/api/check", "", sameOrigin, nil, http.StatusNoContent, "check"},
		"check by a link":                {http.MethodGet, localHost, "/api/check", "", crossSite, nil, http.StatusNotFound, ""},
		"check from another site":        {http.MethodPost, localHost, "/api/check", "", crossSite, nil, http.StatusForbidden, ""},
		"visit":                          {http.MethodPost, localHost, "/api/visits", `{"addresses":["https://a.test/","https://b.test/"]}`, sameOrigin, nil, http.StatusOK, "visit https://a.test/ https://b.test/"},
		"visit invalid address":          {http.MethodPost, localHost, "/api/visits", `{"addresses":["file:///C:/"]}`, sameOrigin, status.ErrInvalidAddress, http.StatusBadRequest, "visit file:///C:/"},
		"visit from another site":        {http.MethodPost, localHost, "/api/visits", `{"addresses":["https://a.test/"]}`, crossSite, nil, http.StatusForbidden, ""},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			request := httptest.NewRequest(testCase.method, testCase.path, strings.NewReader(testCase.body))
			request.Host = testCase.host
			for key, value := range testCase.header {
				request.Header.Set(key, value)
			}
			backend := &fakeBackend{err: testCase.err}
			recorder := send(test, backend, request)
			if recorder.Code != testCase.expected {
				test.Errorf("expected %d, got %d", testCase.expected, recorder.Code)
			}
			if calls := strings.Join(backend.calls, ", "); calls != testCase.call {
				test.Errorf("expected call %q, got %q", testCase.call, calls)
			}
		})
	}
}
