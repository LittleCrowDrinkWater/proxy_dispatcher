package updater

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"proxy_dispatcher/internal/platform"
)

const resultFile = "update_result.json"

// Result 说明上一次更新为什么没有成功，由更新进程留给重新启动的程序。成功时不留下记录。
type Result struct {
	Version string `json:"version"`
	Reason  string `json:"reason"`
}

// ReadResult 在没有失败记录时返回空的结果。
func ReadResult(dataDir string) Result {
	var result Result
	if content, err := os.ReadFile(filepath.Join(dataDir, resultFile)); err == nil {
		_ = json.Unmarshal(content, &result)
	}
	return result
}

// ForgetResult 在重新更新之前调用。
func ForgetResult(dataDir string) error {
	if err := os.Remove(filepath.Join(dataDir, resultFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (result Result) save(dataDir string) error {
	content, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return platform.ReplaceFile(filepath.Join(dataDir, resultFile), content)
}
