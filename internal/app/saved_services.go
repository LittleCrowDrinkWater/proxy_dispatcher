package app

import (
	"maps"
	"slices"

	"proxy_dispatcher/internal/scope"
)

// savedServices 是用户在页面上对服务的全部调整，保存在磁盘上。
type savedServices struct {
	Added   []string                `json:"added"`
	Changes map[string]scope.Change `json:"changes"`
}

func (saved savedServices) clone() savedServices {
	cloned := savedServices{Added: slices.Clone(saved.Added), Changes: maps.Clone(saved.Changes)}
	if cloned.Changes == nil {
		cloned.Changes = make(map[string]scope.Change)
	}
	return cloned
}

func (saved savedServices) withChange(name string, change scope.Change) savedServices {
	updated := saved.clone()
	delete(updated.Changes, name)
	if !change.IsEmpty() {
		updated.Changes[name] = change
	}
	return updated
}

func (saved savedServices) withRenamed(name, renamed string) savedServices {
	updated := saved.withChange(name, scope.Change{}).withChange(renamed, saved.Changes[name])
	for i := range updated.Added {
		if updated.Added[i] == name {
			updated.Added[i] = renamed
		}
	}
	return updated
}

func (saved savedServices) without(name string) savedServices {
	updated := saved.withChange(name, scope.Change{})
	updated.Added = slices.DeleteFunc(updated.Added, func(added string) bool { return added == name })
	return updated
}
