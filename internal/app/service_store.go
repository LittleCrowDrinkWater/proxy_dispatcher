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
	"proxy_dispatcher/internal/probe"
	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

const serviceLimit = 20

// serviceStore 把配置里的服务和用户在页面上的调整合在一起。
type serviceStore struct {
	path       string
	configured []settings.ServiceSettings
	// damagedCopy 不为空时表示保存的内容读不出来，原文另存在这里
	damagedCopy string

	// mutex 保护以下内容：网页读取时主循环可能正在修改
	mutex sync.Mutex
	saved savedServices
	// sources 是全部来源的名称，配置里的在前
	sources []string
}

func loadServices(path string, configured *settings.Settings) (*serviceStore, error) {
	store := &serviceStore{path: path, configured: configured.Services}
	for _, source := range configured.Sources {
		store.sources = append(store.sources, source.Name)
	}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read service settings: %w", err)
	}
	if !store.restore(content) {
		// 按配置文件也能启动，但下次保存会覆盖原文件，先留一份
		store.saved, store.damagedCopy = savedServices{}, path+".damaged"
		if err := platform.ReplaceFile(store.damagedCopy, content); err != nil {
			return nil, fmt.Errorf("keep the damaged service settings: %w", err)
		}
	}
	return store, nil
}

func (store *serviceStore) restore(content []byte) bool {
	if err := json.Unmarshal(content, &store.saved); err != nil {
		return false
	}
	for _, change := range store.saved.Changes {
		if !change.IsValid() {
			return false
		}
	}
	return !slices.ContainsFunc(store.saved.Added, func(name string) bool { return !settings.IsServiceName(name) })
}

// list 返回全部服务，页面上添加的排在最后。它们没有自己的网站，由页面上的规则指定，其余和默认服务一样。
func (store *serviceStore) list() []settings.ServiceSettings {
	removed := store.removed()
	services := slices.DeleteFunc(slices.Clone(store.configured), func(service settings.ServiceSettings) bool { return slices.Contains(removed, service.Name) })
	defaultIndex := slices.IndexFunc(services, settings.ServiceSettings.IsDefault)
	for _, name := range store.current().Added {
		// 后来在配置文件里写了同名的服务，以配置文件为准
		if defaultIndex >= 0 && !isTaken(services, name) && !isTaken(store.configured, name) {
			added := services[defaultIndex]
			added.Name, added.Match = name, nil
			services = append(services, added)
		}
	}
	return services
}

// removed 返回配置文件里有、但在页面上删除了的服务。配置文件后来改过，使它变得不能删除时，以配置文件为准。
func (store *serviceStore) removed() []string {
	var names []string
	saved := store.current()
	for _, service := range store.configured {
		if slices.Contains(saved.Removed, service.Name) && deletionProblem(service) == nil {
			names = append(names, service.Name)
		}
	}
	return names
}

func (store *serviceStore) find(name string) (settings.ServiceSettings, bool) {
	services := store.list()
	index := slices.IndexFunc(services, func(service settings.ServiceSettings) bool { return service.Name == name })
	if index < 0 {
		return settings.ServiceSettings{}, false
	}
	return services[index], true
}

func (store *serviceStore) isConfigured(name string) bool {
	return slices.ContainsFunc(store.configured, func(service settings.ServiceSettings) bool { return service.Name == name })
}

func (store *serviceStore) resolve(service settings.ServiceSettings) (scope.Plan, error) {
	return store.apply(service, store.current().Changes[service.Name])
}

func (store *serviceStore) apply(service settings.ServiceSettings, change scope.Change) (scope.Plan, error) {
	automatic, err := service.Selectors()
	if err != nil {
		return scope.Plan{}, err
	}
	manual, err := service.ManualSelectors()
	if err != nil {
		return scope.Plan{}, err
	}
	plan := scope.Plan{Policy: service.Policy, Sensitivity: settings.SensitivityStandard, Selection: scope.Selection{Automatic: automatic, Manual: manual}}
	if change.Policy != "" {
		plan.Policy = change.Policy
	}
	if change.Sensitivity != "" {
		plan.Sensitivity = change.Sensitivity
	}
	if change.Scope != nil {
		plan.Selection = change.Scope.Selectors(store.sourceNames(), plan.Selection, isRegionLimited(service))
	}
	return plan, nil
}

func (store *serviceStore) checkName(name string) error {
	services := store.list()
	if err := checkName(services, name); err != nil {
		return err
	}
	if len(services) >= serviceLimit {
		return scope.ProblemTooManyServices
	}
	return nil
}

func (store *serviceStore) checkDeletion(name string) error {
	service, exists := store.find(name)
	if !exists {
		return status.ErrUnknownService
	}
	return deletionProblem(service)
}

// deletionProblem 说明服务为什么不能删除。删除负责 Claude 的服务之后，那些流量会改用默认服务，它不检查地区。
func deletionProblem(service settings.ServiceSettings) error {
	switch {
	case service.IsDefault():
		return scope.ProblemDefault
	case isRegionLimited(service):
		return scope.ProblemRegionLimited
	}
	return nil
}

// checkRename 只允许改在页面上添加的服务。配置文件里删除过的服务以后可能恢复，所以它的名称也不能用。
func (store *serviceStore) checkRename(name, renamed string) error {
	if _, exists := store.find(name); !exists {
		return status.ErrUnknownService
	}
	if store.isConfigured(name) {
		return scope.ProblemConfigured
	}
	others := slices.DeleteFunc(store.list(), func(service settings.ServiceSettings) bool { return service.Name == name })
	return checkName(append(others, store.configured...), renamed)
}

// without 删除一个服务。配置文件里的只记下来，不改那个文件。
func (store *serviceStore) without(name string) savedServices {
	updated := store.current().without(name)
	if store.isConfigured(name) {
		updated.Removed = append(updated.Removed, name)
	}
	return updated
}

// withAdded 让新的服务从默认服务现在的设置开始，加上就能使用。
func (store *serviceStore) withAdded(name string) savedServices {
	saved := store.current()
	index := slices.IndexFunc(store.configured, settings.ServiceSettings.IsDefault)
	updated := saved.withChange(name, saved.Changes[store.configured[index].Name])
	updated.Added = append(updated.Added, name)
	return updated
}

func (store *serviceStore) sourceNames() []string {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.sources
}

func (store *serviceStore) setSources(names []string) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.sources = names
}

func (store *serviceStore) current() savedServices {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.saved
}

func (store *serviceStore) save(updated savedServices) error {
	content, err := json.MarshalIndent(updated, "", "  ")
	if err != nil {
		return fmt.Errorf("encode service settings: %w", err)
	}
	if err := platform.ReplaceFile(store.path, content); err != nil {
		return fmt.Errorf("save service settings: %w", err)
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.saved = updated
	return nil
}

// routingServices 返回页面上的规则可以指向的服务。
func (store *serviceStore) routingServices() ([]routing.Service, error) {
	var services []routing.Service
	for _, service := range store.list() {
		plan, err := store.resolve(service)
		if err != nil {
			return nil, err
		}
		services = append(services, routing.Service{Name: service.Name, CanCarryClaude: isRegionLimited(service) || !plan.Selection.CanUseDirect()})
	}
	return services, nil
}

func isRegionLimited(service settings.ServiceSettings) bool {
	return slices.ContainsFunc(service.Domains(), probe.IsRegionLimited)
}

func checkName(services []settings.ServiceSettings, name string) error {
	if !settings.IsServiceName(name) {
		return scope.ProblemNameInvalid
	}
	if isTaken(services, name) {
		return scope.ProblemNameTaken
	}
	return nil
}

// isTaken 不区分大小写：每个服务有自己的规则文件，而 Windows 的文件名不区分大小写。
func isTaken(services []settings.ServiceSettings, name string) bool {
	return slices.ContainsFunc(services, func(service settings.ServiceSettings) bool { return strings.EqualFold(service.Name, name) })
}
