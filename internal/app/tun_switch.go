package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
)

// tunSwitch 记录用户是否要打开 TUN，以及它现在是否开着。前者保存在文件里，下次启动时继续有效。
type tunSwitch struct {
	mutex    sync.Mutex
	path     string
	isWanted bool
	// isActive 表示内核应当带着 TUN 运行，isUp 表示它已经启动完成
	isActive bool
	isUp     bool
	problem  string
	// clearSince 是障碍消失的时间，为零表示仍有障碍
	clearSince time.Time
}

type tunRecord struct {
	IsWanted bool `json:"is_wanted"`
}

func newTunSwitch(path string) *tunSwitch {
	return &tunSwitch{path: path}
}

func (tun *tunSwitch) load() error {
	content, err := os.ReadFile(tun.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the tun record: %w", err)
	}
	var record tunRecord
	// 内容损坏时按没有打开处理
	_ = json.Unmarshal(content, &record)
	tun.mutex.Lock()
	defer tun.mutex.Unlock()
	tun.isWanted = record.IsWanted
	return nil
}

// want 保存用户的选择，并清除之前的失败记录。
func (tun *tunSwitch) want(isWanted bool) error {
	tun.mutex.Lock()
	defer tun.mutex.Unlock()
	tun.isWanted = isWanted
	tun.problem = ""
	content, err := json.Marshal(tunRecord{IsWanted: isWanted})
	if err == nil {
		err = platform.ReplaceFile(tun.path, content)
	}
	if err != nil {
		return fmt.Errorf("save the tun record: %w", err)
	}
	return nil
}

func (tun *tunSwitch) setActive(isActive bool) {
	tun.mutex.Lock()
	defer tun.mutex.Unlock()
	tun.isActive = isActive
	tun.isUp = false
	tun.clearSince = time.Time{}
	if isActive {
		tun.problem = ""
	}
}

func (tun *tunSwitch) setUp(isUp bool) {
	tun.mutex.Lock()
	defer tun.mutex.Unlock()
	tun.isUp = isUp
}

// fail 记录没有打开的原因。本次运行不再自动重试，否则会反复中断网络。
func (tun *tunSwitch) fail(reason error) {
	tun.mutex.Lock()
	defer tun.mutex.Unlock()
	tun.isActive = false
	tun.problem = reason.Error()
}

func (tun *tunSwitch) isOn() bool {
	tun.mutex.Lock()
	defer tun.mutex.Unlock()
	return tun.isActive
}

func (tun *tunSwitch) state() (status.TunState, string) {
	tun.mutex.Lock()
	defer tun.mutex.Unlock()
	switch {
	case tun.isActive && tun.isUp:
		return status.TunOn, ""
	case tun.isActive:
		return status.TunStarting, ""
	case tun.problem != "":
		return status.TunFailed, tun.problem
	case tun.isWanted:
		return status.TunWaiting, ""
	default:
		return status.TunOff, ""
	}
}

// hasBeenClear 判断障碍是否已经消失了一段时间，需要定期调用。
func (tun *tunSwitch) hasBeenClear(isClear bool, required time.Duration) bool {
	tun.mutex.Lock()
	defer tun.mutex.Unlock()
	if !isClear {
		tun.clearSince = time.Time{}
		return false
	}
	if tun.clearSince.IsZero() {
		tun.clearSince = time.Now()
	}
	return time.Since(tun.clearSince) >= required
}
