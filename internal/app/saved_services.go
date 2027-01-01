package app

import (
	"maps"
	"slices"

	"proxy_dispatcher/internal/scope"
)

// savedServices 是用户在页面上对服务的全部调整，保存在磁盘上。
type savedServices struct {
	Added []string `json:"added"`
	// Removed 是配置文件里有、但用户在页面上删除了的服务
	Removed []string                `json:"removed,omitempty"`
	Changes map[string]scope.Change `json:"changes"`
}

func (saved savedServices) clone() savedServices {
	cloned := savedServices{Added: slices.Clone(saved.Added), Removed: slices.Clone(saved.Removed), Changes: maps.Clone(saved.Changes)}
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

// withSource 让服务可以自动选择一个新来源的全部节点，其他来源的用法不变。
func (saved savedServices) withSource(name, source string) savedServices {
	change := saved.Changes[name]
	updated := scope.Scope{Sources: make(map[string]scope.SourceScope)}
	if change.Scope != nil {
		updated.Direct = change.Scope.Direct
		maps.Copy(updated.Sources, change.Scope.Sources)
	}
	updated.Sources[source] = scope.SourceScope{Others: scope.UseAutomatic}
	change.Scope = &updated
	return saved.withChange(name, change)
}

// withoutSource 去掉所有服务对一个来源的设置，否则以后添加同名的来源时会沿用。
func (saved savedServices) withoutSource(source string) savedServices {
	updated := saved.clone()
	for name, change := range saved.Changes {
		if change.Scope == nil {
			continue
		}
		remaining := scope.Scope{Direct: change.Scope.Direct, Sources: maps.Clone(change.Scope.Sources)}
		delete(remaining.Sources, source)
		change.Scope = &remaining
		if remaining.IsEmpty() {
			change.Scope = nil
		}
		updated = updated.withChange(name, change)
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

func (saved savedServices) withRestored(name string) savedServices {
	updated := saved.clone()
	updated.Removed = slices.DeleteFunc(updated.Removed, func(removed string) bool { return removed == name })
	return updated
}
