package activity

import (
	"regexp"
	"slices"
	"sync"
	"time"

	"proxy_dispatcher/internal/status"
)

const entryLimit = 1000

var webAddress = regexp.MustCompile(`(https?://)(?:[^\s"'/?#@]*@)?([^\s"'/?#]+)[/?#][^\s"']+`)

// LogHistory 保留最近的日志，只在内存里，程序退出后消失。
type LogHistory struct {
	mutex    sync.Mutex
	entries  []status.LogEntry
	sequence int64
	now      func() time.Time
}

func NewLogHistory() *LogHistory {
	return &LogHistory{now: time.Now}
}

func (history *LogHistory) Add(origin status.LogOrigin, level status.LogLevel, text string) {
	history.mutex.Lock()
	defer history.mutex.Unlock()
	history.sequence++
	entry := status.LogEntry{Sequence: history.sequence, At: history.now(), Level: level, Origin: origin, Text: hideAddresses(text)}
	history.entries = append(history.entries, entry)
	if excess := len(history.entries) - entryLimit; excess > 0 {
		history.entries = slices.Delete(history.entries, 0, excess)
	}
}

// After 返回序号更大的日志，从旧到新排列。
func (history *LogHistory) After(sequence int64) []status.LogEntry {
	history.mutex.Lock()
	defer history.mutex.Unlock()
	// 程序重启后序号从头开始，而页面还拿着上次运行的序号
	if sequence > history.sequence {
		sequence = 0
	}
	first, _ := slices.BinarySearchFunc(history.entries, sequence+1, func(entry status.LogEntry, wanted int64) int {
		return int(entry.Sequence - wanted)
	})
	return append(make([]status.LogEntry, 0, len(history.entries)-first), history.entries[first:]...)
}

// hideAddresses 去掉网址里域名以外的部分：订阅地址通常带有账号凭据，更新失败时会原样出现在日志里。
func hideAddresses(text string) string {
	return webAddress.ReplaceAllString(text, "$1$2/…")
}
