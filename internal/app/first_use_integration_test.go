package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

// 下载后第一次使用：没有配置文件，来源在页面上添加，最后从页面退出。
func TestFirstUseWithoutConfigurationFile(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	configured.Sources = nil
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicyPreferOrder}}
	_, client := startFakeClient(test, "client")

	memory := &memoryAccess{current: originalProxy}
	finished := make(chan error, 1)
	starts := 0
	go func() {
		defer close(finished)
		finished <- RunWithRestarts(test.Context(), configured, func(configured *settings.Settings) *Dispatcher {
			starts++
			dispatcher := newTestDispatcher(test, configured)
			dispatcher.systemProxy = newTestSystemProxy(memory, dispatcher.settings)
			return dispatcher
		})
	}()
	// 中途失败时也要等它结束，否则临时目录删不掉
	test.Cleanup(func() { <-finished })
	waitUntil(test, "the page can be opened", func() bool {
		response, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/status", configured.WebPort))
		if err != nil {
			return false
		}
		_ = response.Body.Close()
		return fetchStatus(test, configured).Phase == status.PhaseRunning
	})
	if answer := fetch(test, configured, "any.test"); answer != "" {
		test.Errorf("a request without any source was answered: %q", answer)
	}

	send(test, configured, http.MethodPut, "sources/client", fmt.Sprintf(`{"kind":"local_proxy","value":%q,"services":["global"]}`, client.Endpoint), http.StatusNoContent)
	waitUntil(test, "the first source is used", func() bool { return fetch(test, configured, "any.test") == "client" })
	send(test, configured, http.MethodPut, "system_proxy", `{"is_on":true}`, http.StatusNoContent)
	if current, _ := memory.Read(); current == originalProxy {
		test.Error("the system proxy was not turned on")
	}

	send(test, configured, http.MethodPost, "exit", "", http.StatusNoContent)
	if err := <-finished; err != nil {
		test.Errorf("exiting on the page returned an error: %v", err)
	}
	if starts != 1 {
		test.Errorf("the program was started %d times", starts)
	}
	if current, _ := memory.Read(); current != originalProxy {
		test.Errorf("the system proxy was not restored: %+v", current)
	}
	for _, name := range []string{"running_page.json", "core_process.json"} {
		if _, err := os.Stat(filepath.Join(configured.DataDir, name)); !os.IsNotExist(err) {
			test.Errorf("%s still exists after exiting, error %v", name, err)
		}
	}
}
