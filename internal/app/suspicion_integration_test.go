package app

import (
	"fmt"
	"os/exec"
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
)

// 定期检测的间隔远大于允许的时间，能及时换走就说明用户的连接触发了检测。
func TestFailingConnectionsTriggerACheck(test *testing.T) {
	cases := map[string]func(first *fakeClient, source *settings.SourceSettings, close func()){
		"the client accepts but never answers": func(first *fakeClient, _ *settings.SourceSettings, _ func()) { first.isSilent.Store(true) },
		"the client refuses connections":       func(_ *fakeClient, _ *settings.SourceSettings, close func()) { close() },
	}
	for name, breakClient := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			configured := newIntegrationSettings(test)
			first, firstSource, closeFirst := startClosableClient(test, "first")
			_, secondSource := startFakeClient(test, "second")
			configured.Sources = []settings.SourceSettings{firstSource, secondSource}
			configured.Services = []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicySticky, Outlets: []string{"first", "second"}}}
			dispatcher := newTestDispatcher(test, configured)
			dispatcher.timing.Interval = time.Minute
			runDispatcher(test, dispatcher)
			waitUntil(test, "the first client is used", func() bool { return fetch(test, configured, "any.test") == "first" })
			// 等启动后的第一轮彻底结束，之后一分钟内不会有定期的检测
			time.Sleep(time.Second)

			breakClient(first, &firstSource, closeFirst)
			started := time.Now()
			for i := range 3 {
				// 浏览器会等很久才放弃
				request := exec.Command("curl", "-s", "-m", "20", "-x", fmt.Sprintf("http://127.0.0.1:%d", configured.ListenPort), fmt.Sprintf("http://site%d.test/", i))
				if err := request.Start(); err != nil {
					test.Fatal(err)
				}
				test.Cleanup(func() { _ = request.Process.Kill(); _ = request.Wait() })
			}
			for selectedOutlet(configured, "global") != "second" {
				if time.Since(started) > 40*time.Second {
					test.Fatal("the failing client is still used")
				}
				time.Sleep(100 * time.Millisecond)
			}
			test.Logf("switched after %v", time.Since(started).Round(100*time.Millisecond))
		})
	}
}
