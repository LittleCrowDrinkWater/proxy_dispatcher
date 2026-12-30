package elevation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"proxy_dispatcher/internal/platform"
)

const (
	removeTimeout  = 2 * time.Second
	removeInterval = 10 * time.Millisecond
)

// Request 是主程序交给宿主进程的启动参数，保存在数据目录里。主程序异常退出后，也靠它找到仍在运行的宿主。
type Request struct {
	Port   int    `json:"port"`
	Secret string `json:"secret"`
}

// 不读取环境变量里的代理设置，否则控制请求会被送进代理
var hostClient = &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}

func requestPath(dataDir string) string {
	return filepath.Join(dataDir, "core_host.json")
}

func loadRequest(dataDir string) (Request, error) {
	var request Request
	content, err := os.ReadFile(requestPath(dataDir))
	if err != nil {
		return request, fmt.Errorf("read the core host request: %w", err)
	}
	if err := json.Unmarshal(content, &request); err != nil || request.Port == 0 || request.Secret == "" {
		return request, fmt.Errorf("the core host request is not valid: %v", err)
	}
	return request, nil
}

// removeRequest 在文件被占用时重试：Windows 不允许删除其他进程正在读取的文件，而宿主启动时就会读取它。
func removeRequest(dataDir string) error {
	for deadline := time.Now().Add(removeTimeout); ; time.Sleep(removeInterval) {
		err := os.Remove(requestPath(dataDir))
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("remove the core host request: %w", err)
		}
	}
}

func (request Request) save(dataDir string) error {
	content, err := json.Marshal(request)
	if err == nil {
		err = platform.ReplaceFile(requestPath(dataDir), content)
	}
	if err != nil {
		return fmt.Errorf("save the core host request: %w", err)
	}
	return nil
}

func (request Request) address() string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(request.Port))
}

// call 在宿主按预期应答时返回空，端口被别的程序占用时也会返回错误。
func (request Request) call(ctx context.Context, method, path string) error {
	prepared, err := http.NewRequestWithContext(ctx, method, "http://"+request.address()+path, nil)
	if err != nil {
		return err
	}
	prepared.Header.Set("Authorization", "Bearer "+request.Secret)
	response, err := hostClient.Do(prepared)
	if err != nil {
		return fmt.Errorf("call the core host: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("call the core host: unexpected status %d", response.StatusCode)
	}
	return nil
}
