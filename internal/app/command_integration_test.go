package app

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
)

func TestSimultaneousOperationsDoNotWaitForTheCheck(test *testing.T) {
	test.Parallel()
	configured := newIntegrationSettings(test)
	ports, err := allocatePorts(1)
	if err != nil {
		test.Fatal(err)
	}
	configured.WebPort = ports[0]
	client, source := startFakeClient(test, "first")
	configured.Sources = []settings.SourceSettings{source}
	configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"first"}}}
	startDispatcher(test, configured)
	waitUntil(test, "the client is used", func() bool { return fetch(test, configured, "any.test") == "first" })
	// 没有应答的出口要等到超时，一轮检测因此持续好几秒
	client.isSilent.Store(true)

	address := fmt.Sprintf("http://127.0.0.1:%d/api/page_rules", configured.WebPort)
	for range 5 {
		var group sync.WaitGroup
		for i := range 4 {
			group.Go(func() {
				started := time.Now()
				request, err := http.NewRequestWithContext(test.Context(), http.MethodPut, address, strings.NewReader(fmt.Sprintf(`{"kind":"site","value":"site%d.test","action":"block"}`, i)))
				if err != nil {
					test.Error(err)
					return
				}
				response, err := http.DefaultClient.Do(request)
				if err != nil {
					test.Error(err)
					return
				}
				defer response.Body.Close()
				answer, _ := io.ReadAll(response.Body)
				if spent := time.Since(started); response.StatusCode != http.StatusNoContent || spent > 1500*time.Millisecond {
					test.Errorf("the operation took %v and ended with %d %s", spent, response.StatusCode, answer)
				}
			})
		}
		group.Wait()
		// 让下一轮检测开始
		time.Sleep(200 * time.Millisecond)
	}
}
