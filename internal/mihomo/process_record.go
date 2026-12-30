package mihomo

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"proxy_dispatcher/internal/platform"
)

// ProcessRecord 保存在磁盘上，用于找到上次异常退出后仍在运行的 mihomo。
type ProcessRecord struct {
	ProcessID int   `json:"process_id"`
	CreatedAt int64 `json:"created_at"`
}

const leftoverExitTimeout = 5 * time.Second

// StopLeftover 结束记录中的 mihomo，返回是否确实结束了一个进程。
func StopLeftover(recordPath string) (bool, error) {
	content, err := os.ReadFile(recordPath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read process record: %w", err)
	}
	var record ProcessRecord
	if err := json.Unmarshal(content, &record); err != nil || record.CreatedAt == 0 {
		return false, removeRecord(recordPath)
	}
	createdAt, err := platform.ProcessCreationTime(record.ProcessID)
	if err != nil || createdAt != record.CreatedAt {
		return false, removeRecord(recordPath)
	}
	process, err := os.FindProcess(record.ProcessID)
	if err != nil {
		return false, removeRecord(recordPath)
	}
	killError := process.Kill()
	// 结束一个已经退出的进程会返回「拒绝访问」，所以以进程是否真的退出为准。
	// 没有退出时保留记录，否则以后再也找不到它
	if !platform.WaitForExit(record.ProcessID, leftoverExitTimeout) {
		return false, fmt.Errorf("the core left by the previous run (process %d) is still running, end it manually: %w", record.ProcessID, errors.Join(killError, os.ErrDeadlineExceeded))
	}
	return killError == nil, removeRecord(recordPath)
}

func removeRecord(recordPath string) error {
	if err := os.Remove(recordPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove process record: %w", err)
	}
	return nil
}

func saveProcessRecord(recordPath string, processID int) error {
	createdAt, err := platform.ProcessCreationTime(processID)
	if errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	if err != nil {
		return err
	}
	content, err := json.Marshal(ProcessRecord{ProcessID: processID, CreatedAt: createdAt})
	if err != nil {
		return err
	}
	return os.WriteFile(recordPath, content, 0o600)
}
