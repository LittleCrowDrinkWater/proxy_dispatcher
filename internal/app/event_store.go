package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/status"
)

// eventStore 保存切换记录，重启之后页面上还能看到。
type eventStore struct {
	path string
	// newest 是已经保存的最近一条
	newest status.Event
}

// loadEvents 读取上次运行留下的记录。内容损坏时从头开始，不值得因此无法启动。
func loadEvents(path string) (*eventStore, []status.Event, error) {
	store := &eventStore{path: path}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return store, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read the switch records: %w", err)
	}
	var events []status.Event
	if json.Unmarshal(content, &events) != nil {
		return store, nil, nil
	}
	return store, events, nil
}

// save 在有新记录时才写文件，events 从新到旧排列。
func (store *eventStore) save(events []status.Event) error {
	if len(events) == 0 || events[0] == store.newest {
		return nil
	}
	content, err := json.Marshal(events)
	if err != nil {
		return fmt.Errorf("encode the switch records: %w", err)
	}
	// 写不进去时也不再重试，否则每一轮都会报错
	store.newest = events[0]
	if err := platform.ReplaceFile(store.path, content); err != nil {
		return fmt.Errorf("save the switch records: %w", err)
	}
	return nil
}
