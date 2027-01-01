package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/updater"
)

func TestSelfBuiltProgramIsNotUpdated(test *testing.T) {
	test.Parallel()
	configured, _ := newPortSettings(test)
	dispatcher := newTestDispatcher(test, configured)
	runDispatcher(test, dispatcher)
	waitUntil(test, "the program is running", dispatcher.isReady)
	var described status.Program
	call(test, configured, http.MethodGet, "/api/program", "", http.StatusOK, &described)
	if described.IsUpdatable || described.Update.Stage != status.UpdateIdle {
		test.Errorf("a program built for a test cannot be updated, got %+v", described)
	}
	call(test, configured, http.MethodPost, "/api/update", `{"version":"v1.1.0"}`, http.StatusUnprocessableEntity, nil)
}

func TestFailedUpdateIsExplained(test *testing.T) {
	test.Parallel()
	configured, _ := newPortSettings(test)
	origin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case strings.HasSuffix(request.URL.Path, "/releases/latest"):
			http.Redirect(writer, request, "/releases/tag/v1.1.0", http.StatusFound)
		case strings.HasSuffix(request.URL.Path, ".sha256"):
			_, _ = writer.Write([]byte("0000"))
		}
	}))
	test.Cleanup(origin.Close)
	folder := test.TempDir()
	dispatcher := newTestDispatcher(test, configured)
	dispatcher.updateOrigin = updater.Origin{Address: origin.URL}
	dispatcher.installation = updater.Installation{Executable: filepath.Join(folder, "proxy_dispatcher.exe"), Version: "v1.0.0", DataDir: configured.DataDir}
	// 上一次更新时留下的记录，版本比现在的新才需要说明
	result := filepath.Join(configured.DataDir, "update_result.json")
	if err := os.WriteFile(result, []byte(`{"version":"v1.0.5","reason":"simulated"}`), 0o600); err != nil {
		test.Fatal(err)
	}
	runDispatcher(test, dispatcher)
	waitUntil(test, "the program is running", dispatcher.isReady)
	describe := func() status.Program {
		var program status.Program
		call(test, configured, http.MethodGet, "/api/program", "", http.StatusOK, &program)
		return program
	}
	if described := describe(); !described.IsUpdatable || described.Update.Problem != status.UpdateProblemReplacement || described.Update.Version != "v1.0.5" {
		test.Errorf("the last failure is missing: %+v", described)
	}
	var release status.Release
	call(test, configured, http.MethodPost, "/api/latest_release", "", http.StatusOK, &release)
	if !release.IsNewer || release.Version != "v1.1.0" || release.Address != origin.URL+"/releases/tag/v1.1.0" {
		test.Errorf("unexpected release %+v", release)
	}
	call(test, configured, http.MethodPost, "/api/update", `{"version":"v1.0.0"}`, http.StatusUnprocessableEntity, nil)
	call(test, configured, http.MethodPost, "/api/update", `{"version":"v1.1.0"}`, http.StatusNoContent, nil)
	waitUntil(test, "the damaged download is reported", func() bool { return describe().Update.Problem == status.UpdateProblemDamaged })
	if !isOperable(test, configured) || fetchStatus(test, configured).Version != "v1.0.0" {
		test.Error("the running program was disturbed")
	}
	if _, err := os.Stat(result); !os.IsNotExist(err) {
		test.Errorf("the former failure must be forgotten, got %v", err)
	}
}
