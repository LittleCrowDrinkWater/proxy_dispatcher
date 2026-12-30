package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
)

const sourceLimit = 20

// sourceStore 把配置里的来源和用户在页面上添加的合在一起。
type sourceStore struct {
	path       string
	configured []settings.SourceSettings
	// damagedCopy 不为空时表示保存的内容读不出来，原文另存在这里
	damagedCopy string

	// mutex 保护 added：网页读取时主循环可能正在修改
	mutex sync.Mutex
	added []settings.AddedSource
}

func loadSources(path string, configured []settings.SourceSettings) (*sourceStore, error) {
	store := &sourceStore{path: path, configured: configured}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read sources: %w", err)
	}
	isUnusable := func(added settings.AddedSource) bool {
		_, err := added.Settings()
		return err != nil
	}
	if json.Unmarshal(content, &store.added) != nil || slices.ContainsFunc(store.added, isUnusable) {
		// 没有这些来源也要能启动，但下次保存会覆盖原文件，先留一份
		store.added, store.damagedCopy = nil, path+".damaged"
		if err := platform.ReplaceFile(store.damagedCopy, content); err != nil {
			return nil, fmt.Errorf("keep the damaged sources: %w", err)
		}
	}
	return store, nil
}

// list 返回全部来源，页面上添加的排在最后。
func (store *sourceStore) list() []settings.SourceSettings {
	sources := slices.Clone(store.configured)
	for _, added := range store.current() {
		// 后来在配置文件里写了同名的来源，以配置文件为准
		if converted, err := added.Settings(); err == nil && !isSourceTaken(sources, added.Name) {
			sources = append(sources, converted)
		}
	}
	return sources
}

func (store *sourceStore) current() []settings.AddedSource {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.added
}

func (store *sourceStore) save(added []settings.AddedSource) error {
	content, err := json.MarshalIndent(slices.Concat([]settings.AddedSource{}, added), "", "  ")
	if err != nil {
		return fmt.Errorf("encode sources: %w", err)
	}
	if err := platform.ReplaceFile(store.path, content); err != nil {
		return fmt.Errorf("save sources: %w", err)
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.added = added
	return nil
}

func (store *sourceStore) isConfigured(name string) bool {
	return isSourceTaken(store.configured, name)
}

func (store *sourceStore) checkName(name string) error {
	if !settings.IsSourceName(name) {
		return settings.ProblemSourceNameInvalid
	}
	sources := store.list()
	if isSourceTaken(sources, name) {
		return settings.ProblemSourceNameTaken
	}
	if len(sources) >= sourceLimit {
		return settings.ProblemTooManySources
	}
	return nil
}

// findAdded 找出在页面上添加的来源，只有这样的才能修改和删除。
func (store *sourceStore) findAdded(name string) (settings.AddedSource, error) {
	if store.isConfigured(name) {
		return settings.AddedSource{}, settings.ProblemSourceConfigured
	}
	added := store.current()
	index := slices.IndexFunc(added, func(candidate settings.AddedSource) bool { return candidate.Name == name })
	if index < 0 {
		return settings.AddedSource{}, settings.ProblemSourceUnknown
	}
	return added[index], nil
}

// with 返回加入一个来源之后的内容，已经有同名的就换掉它。
func (store *sourceStore) with(added settings.AddedSource) []settings.AddedSource {
	updated := slices.Clone(store.current())
	index := slices.IndexFunc(updated, func(candidate settings.AddedSource) bool { return candidate.Name == added.Name })
	if index < 0 {
		return append(updated, added)
	}
	updated[index] = added
	return updated
}

func (store *sourceStore) without(name string) []settings.AddedSource {
	return slices.DeleteFunc(slices.Clone(store.current()), func(candidate settings.AddedSource) bool { return candidate.Name == name })
}

// isSourceTaken 不区分大小写：每个来源有自己的节点文件，而 Windows 的文件名不区分大小写。
func isSourceTaken(sources []settings.SourceSettings, name string) bool {
	return slices.ContainsFunc(sources, func(source settings.SourceSettings) bool { return strings.EqualFold(source.Name, name) })
}
