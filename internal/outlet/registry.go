package outlet

import (
	"fmt"
	"slices"
	"sync"
)

// Registry 按登记顺序保存出口，可以并发使用。
type Registry struct {
	mutex   sync.RWMutex
	outlets []Outlet
}

func NewRegistry() *Registry {
	return &Registry{}
}

func (registry *Registry) Add(candidate Outlet) error {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()
	if slices.ContainsFunc(registry.outlets, func(existing Outlet) bool { return existing.Name == candidate.Name }) {
		return fmt.Errorf("outlet %q is already registered", candidate.Name)
	}
	registry.outlets = append(registry.outlets, candidate)
	return nil
}

// ReplaceSource 用新的一批出口替换某个来源的全部出口，用于订阅更新。
func (registry *Registry) ReplaceSource(source string, replacements []Outlet) error {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()
	updated := slices.DeleteFunc(slices.Clone(registry.outlets), func(existing Outlet) bool { return existing.Source == source })
	names := make(map[string]struct{}, len(updated)+len(replacements))
	for _, existing := range updated {
		names[existing.Name] = struct{}{}
	}
	for _, replacement := range replacements {
		if replacement.Source != source {
			return fmt.Errorf("outlet %q does not belong to source %q", replacement.Name, source)
		}
		if _, exists := names[replacement.Name]; exists {
			return fmt.Errorf("outlet %q is already registered", replacement.Name)
		}
		names[replacement.Name] = struct{}{}
		updated = append(updated, replacement)
	}
	registry.outlets = updated
	return nil
}

func (registry *Registry) Has(name string) bool {
	return slices.ContainsFunc(registry.All(), func(registered Outlet) bool { return registered.Name == name })
}

// Source 返回某个来源的全部出口。
func (registry *Registry) Source(name string) []Outlet {
	return slices.DeleteFunc(registry.All(), func(registered Outlet) bool { return registered.Source != name })
}

func (registry *Registry) All() []Outlet {
	registry.mutex.RLock()
	defer registry.mutex.RUnlock()
	return slices.Clone(registry.outlets)
}

// Candidates 按选择器的先后顺序返回候选出口，同一个出口只保留第一次出现的位置。
// manualSelectors 选中的出口排在最后，同时被 selectors 选中时位置不变，但仍然只能手动选定。
func (registry *Registry) Candidates(selectors, manualSelectors []Selector) []Candidate {
	registered := registry.All()
	seen := make(map[string]struct{})
	var candidates []Candidate
	for tier, selector := range slices.Concat(selectors, manualSelectors) {
		for _, candidate := range registered {
			if _, exists := seen[candidate.Name]; exists || !selector.Matches(candidate) {
				continue
			}
			seen[candidate.Name] = struct{}{}
			isManualOnly := slices.ContainsFunc(manualSelectors, func(manual Selector) bool { return manual.Matches(candidate) })
			candidates = append(candidates, Candidate{Outlet: candidate, Tier: tier, IsManualOnly: isManualOnly})
		}
	}
	return candidates
}
