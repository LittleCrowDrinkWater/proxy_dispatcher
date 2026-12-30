package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"proxy_dispatcher/internal/monitor"
	"proxy_dispatcher/internal/platform"
)

// selectionStore 保存每个服务最近使用的出口，重启后继续使用同一个。
type selectionStore struct {
	path       string
	selections map[string]monitor.Selection
}

func loadSelections(path string) (*selectionStore, error) {
	store := &selectionStore{path: path, selections: make(map[string]monitor.Selection)}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read saved selections: %w", err)
	}
	if err := json.Unmarshal(content, &store.selections); err != nil || store.selections == nil {
		// 内容损坏时重新选择即可，不值得因此无法启动
		store.selections = make(map[string]monitor.Selection)
	}
	return store, nil
}

func (store *selectionStore) save(service string, selection monitor.Selection) error {
	store.selections[service] = selection
	content, err := json.MarshalIndent(store.selections, "", "  ")
	if err != nil {
		return fmt.Errorf("encode selections: %w", err)
	}
	if err := platform.ReplaceFile(store.path, content); err != nil {
		return fmt.Errorf("save selections: %w", err)
	}
	return nil
}
