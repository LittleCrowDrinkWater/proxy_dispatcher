package web

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
)

const (
	runningPageFile    = "running_page.json"
	runningPageTimeout = 2 * time.Second
)

// runningPage 记录页面现在的网址。端口可能在页面上改过，或者被占用后临时换了一个，看配置文件不一定准。
type runningPage struct {
	Address   string    `json:"address"`
	StartedAt time.Time `json:"started_at"`
}

func RecordPage(dataDir, address string, startedAt time.Time) error {
	content, err := json.Marshal(runningPage{Address: address, StartedAt: startedAt})
	if err != nil {
		return err
	}
	return platform.ReplaceFile(filepath.Join(dataDir, runningPageFile), content)
}

func ForgetPage(dataDir string) {
	_ = os.Remove(filepath.Join(dataDir, runningPageFile))
}

// FindPage 返回使用这个数据目录的程序现在的页面网址，程序没有运行时返回假。
func FindPage(ctx context.Context, dataDir string) (string, bool) {
	address, _, isRunning := FindRunning(ctx, dataDir)
	return address, isRunning
}

// FindRunning 和 FindPage 一样，另外返回程序现在的状态。
//
// 异常退出会留下过时的记录，那个端口之后可能被别的程序使用，所以要核对启动时间。
func FindRunning(ctx context.Context, dataDir string) (string, status.Snapshot, bool) {
	var snapshot status.Snapshot
	content, err := os.ReadFile(filepath.Join(dataDir, runningPageFile))
	if err != nil {
		return "", snapshot, false
	}
	var recorded runningPage
	if err := json.Unmarshal(content, &recorded); err != nil {
		return "", snapshot, false
	}
	ctx, cancel := context.WithTimeout(ctx, runningPageTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, recorded.Address+"/api/status", nil)
	if err != nil {
		return "", snapshot, false
	}
	response, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(request)
	if err != nil {
		return "", snapshot, false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&snapshot) != nil {
		return "", snapshot, false
	}
	return recorded.Address, snapshot, snapshot.StartedAt.Equal(recorded.StartedAt)
}
