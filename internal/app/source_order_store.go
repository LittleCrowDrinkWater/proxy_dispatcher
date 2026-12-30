package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"proxy_dispatcher/internal/platform"
)

// sourceOrderStore 保存用户在页面上调整过的来源顺序。
type sourceOrderStore struct {
	path string
	// configured 是全部来源，配置里的在前，页面上添加的在后
	configured []string
	// order 为空表示没有调整过，否则包含全部来源
	order []string
}

func loadSourceOrder(path string, configured []string) (*sourceOrderStore, error) {
	store := &sourceOrderStore{path: path, configured: configured}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the order of sources: %w", err)
	}
	var saved []string
	// 内容损坏时按配置里的顺序即可，不值得因此无法启动
	if err := json.Unmarshal(content, &saved); err == nil {
		store.order = store.complete(saved)
	}
	return store, nil
}

// complete 去掉配置里已经没有的来源，新增的来源排在最后。
func (store *sourceOrderStore) complete(saved []string) []string {
	var order []string
	for _, name := range saved {
		if slices.Contains(store.configured, name) && !slices.Contains(order, name) {
			order = append(order, name)
		}
	}
	if len(order) == 0 {
		return nil
	}
	for _, name := range store.configured {
		if !slices.Contains(order, name) {
			order = append(order, name)
		}
	}
	return order
}

// setSources 在增减来源之后调用，调整过的顺序保留。
func (store *sourceOrderStore) setSources(names []string) {
	store.configured = names
	store.order = store.complete(store.order)
}

// accepts 要求每个来源恰好出现一次，或者为空。页面打开期间配置可能已经改过。
func (store *sourceOrderStore) accepts(order []string) bool {
	return len(order) == 0 || slices.Equal(slices.Sorted(slices.Values(order)), slices.Sorted(slices.Values(store.configured)))
}

func (store *sourceOrderStore) save(order []string) error {
	content, err := json.Marshal(slices.Concat([]string{}, order))
	if err != nil {
		return fmt.Errorf("encode the order of sources: %w", err)
	}
	if err := platform.ReplaceFile(store.path, content); err != nil {
		return fmt.Errorf("save the order of sources: %w", err)
	}
	store.order = slices.Clone(order)
	return nil
}

// displayed 是页面上显示的顺序。
func (store *sourceOrderStore) displayed() []string {
	if len(store.order) == 0 {
		return store.configured
	}
	return store.order
}
