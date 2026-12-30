package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/routing"
)

// pageRuleStore 保存用户在页面上添加的分流规则，并维护 mihomo 读取的规则文件。
type pageRuleStore struct {
	path    string
	dataDir string
	// damagedCopy 不为空时表示保存的内容读不出来，原文另存在这里
	damagedCopy string

	// mutex 保护规则和它们可以指向的服务：网页读取时主循环可能正在修改
	mutex   sync.Mutex
	rules   []routing.Rule
	checker routing.Checker
	sets    []routing.RuleSet
	// loaded 是 mihomo 已经读取的内容，按规则文件的名称
	loaded map[string]string
}

func loadPageRules(dataDir string, checker routing.Checker) (*pageRuleStore, error) {
	store := &pageRuleStore{
		path: filepath.Join(dataDir, "page_rules.json"), dataDir: dataDir, checker: checker,
		sets: routing.NewRuleSets(checker.Services), loaded: make(map[string]string),
	}
	content, err := os.ReadFile(store.path)
	if errors.Is(err, fs.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read page rules: %w", err)
	}
	if err := json.Unmarshal(content, &store.rules); err != nil {
		// 没有这些规则也要能启动，但下次保存会覆盖原文件，先留一份
		store.rules, store.damagedCopy = nil, store.path+".damaged"
		if err := platform.ReplaceFile(store.damagedCopy, content); err != nil {
			return nil, fmt.Errorf("keep the damaged page rules: %w", err)
		}
	}
	return store, nil
}

func (store *pageRuleStore) list() []routing.Rule {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.rules
}

func (store *pageRuleStore) setServices(services []routing.Service) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.checker.Services = services
	store.sets = routing.NewRuleSets(services)
}

// setBypassedPrograms 说明哪些程序的流量总是直连，指向它们的规则不起作用。
func (store *pageRuleStore) setBypassedPrograms(programs []string) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.checker.BypassedPrograms = programs
}

func (store *pageRuleStore) ruleSets() []routing.RuleSet {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.sets
}

func (store *pageRuleStore) check(rule routing.Rule) (routing.Rule, error) {
	store.mutex.Lock()
	checker := store.checker
	store.mutex.Unlock()
	return checker.Check(rule)
}

// checked 返回全部规则，配置改过之后不能再用的带有原因。
func (store *pageRuleStore) checked() []routing.CheckedRule {
	rules := store.list()
	described := make([]routing.CheckedRule, 0, len(rules))
	for _, rule := range rules {
		problem := routing.Problem("")
		if _, err := store.check(rule); err != nil {
			errors.As(err, &problem)
		}
		described = append(described, routing.CheckedRule{Rule: rule, Problem: problem})
	}
	return described
}

func (store *pageRuleStore) active() []routing.Rule {
	var active []routing.Rule
	for _, rule := range store.list() {
		if normalized, err := store.check(rule); err == nil {
			active = append(active, normalized)
		}
	}
	return active
}

func (store *pageRuleStore) save(rules []routing.Rule) error {
	content, err := json.MarshalIndent(slices.Concat([]routing.Rule{}, rules), "", "  ")
	if err != nil {
		return fmt.Errorf("encode page rules: %w", err)
	}
	if err := platform.ReplaceFile(store.path, content); err != nil {
		return fmt.Errorf("save page rules: %w", err)
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.rules = rules
	return nil
}

// writeAll 在 mihomo 启动之前写好全部规则文件，缺少任何一个它都无法启动。
func (store *pageRuleStore) writeAll() error {
	clear(store.loaded)
	return store.write(func(string) error { return nil })
}

// apply 让正在运行的 mihomo 使用现在的规则，只刷新内容变了的文件。
func (store *pageRuleStore) apply(ctx context.Context, controller *mihomo.Controller) error {
	return store.write(func(name string) error { return controller.ReloadRuleSet(ctx, name) })
}

func (store *pageRuleStore) write(reload func(name string) error) error {
	if err := os.MkdirAll(filepath.Join(store.dataDir, mihomo.RuleSetDirectory), 0o700); err != nil {
		return fmt.Errorf("create rule directory: %w", err)
	}
	active := store.active()
	for _, set := range store.ruleSets() {
		content, err := yaml.Marshal(map[string][]string{"payload": set.Lines(active)})
		if err != nil {
			return fmt.Errorf("encode rule file: %w", err)
		}
		path := filepath.Join(store.dataDir, mihomo.RuleSetPath(set.Name))
		if previous, isLoaded := store.loaded[set.Name]; isLoaded && previous == string(content) {
			continue
		}
		if err := platform.ReplaceFile(path, content); err != nil {
			return fmt.Errorf("write rule file: %w", err)
		}
		if err := reload(set.Name); err != nil {
			return fmt.Errorf("reload rule file: %w", err)
		}
		// 刷新成功才记下来，失败后再次保存时才会重试
		store.loaded[set.Name] = string(content)
	}
	return nil
}

// find 在名称不是规则文件时返回假。
func (store *pageRuleStore) find(name string) (routing.RuleSet, bool) {
	sets := store.ruleSets()
	index := slices.IndexFunc(sets, func(set routing.RuleSet) bool { return strings.EqualFold(set.Name, name) })
	if index < 0 {
		return routing.RuleSet{}, false
	}
	return sets[index], true
}
