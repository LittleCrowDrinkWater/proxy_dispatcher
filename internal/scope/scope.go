package scope

import (
	"slices"

	"proxy_dispatcher/internal/outlet"
	"proxy_dispatcher/internal/probe"
)

// Scope 是一个服务可以使用的全部出口。
type Scope struct {
	Direct  DirectUse              `json:"direct"`
	Sources map[string]SourceScope `json:"sources"`
}

// IsEmpty 表示什么都没有调整。
func (scope Scope) IsEmpty() bool {
	return scope.Direct == DirectAsConfigured && len(scope.Sources) == 0
}

// IsValid 只检查写法，不检查有没有节点符合。
func (scope Scope) IsValid() bool {
	for _, source := range scope.Sources {
		if !source.isValid() {
			return false
		}
	}
	return scope.Direct.isKnown()
}

// Selectors 生成调度用的选择器。sources 是全部来源，服务自己的配置里排过先后的以它为准。
//
// configured 是配置里的选择器，用于这里没有提到的来源：它们没有调整过，或者是保存之后才加进配置的。
// isRegionLimited 表示服务包含 Claude，不支持的地区不论怎么设置都不使用。
func (scope Scope) Selectors(sources []string, configured Selection, isRegionLimited bool) Selection {
	var selection Selection
	direct := outlet.Selector{Source: outlet.DirectName}
	directUse := scope.Direct
	if directUse == DirectAsConfigured {
		directUse = configured.directUse()
	}
	if directUse == DirectFirst {
		selection.Automatic = append(selection.Automatic, direct)
	}
	for _, name := range configured.arrange(sources) {
		source, isSet := scope.Sources[name]
		if !isSet {
			selection.Automatic = append(selection.Automatic, configured.of(name).Automatic...)
			selection.Manual = append(selection.Manual, configured.of(name).Manual...)
			continue
		}
		useOf := func(candidate outlet.Outlet) Use {
			if isRegionLimited && probe.IsUnsupportedCountry(candidate.Region()) {
				return UseNever
			}
			return source.useOf(candidate)
		}
		// 只能手动选定的也包含在前一组里，这样它们留在自己来源的位置上
		selection.Automatic = append(selection.Automatic, outlet.Selector{Source: name, Filter: func(candidate outlet.Outlet) bool { return useOf(candidate) != UseNever }})
		selection.Manual = append(selection.Manual, outlet.Selector{Source: name, Filter: func(candidate outlet.Outlet) bool { return useOf(candidate) == UseManual }})
	}
	switch directUse {
	case DirectLast:
		selection.Automatic = append(selection.Automatic, direct)
	case DirectManual:
		selection.Manual = append(selection.Manual, direct)
	}
	return selection
}

// Describe 把选择器换成页面上的写法，选中的出口不变。每个地区取多数节点的用法，其余节点单独列出。
func Describe(registered []outlet.Outlet, sources []string, selection Selection) Scope {
	scope := Scope{Direct: selection.directUse(), Sources: make(map[string]SourceScope)}
	for _, name := range sources {
		described := SourceScope{Others: selection.usual(name), Regions: make(map[string]Use), Nodes: make(map[string]Use)}
		byRegion := make(map[string][]outlet.Outlet)
		for _, candidate := range registered {
			if candidate.Source == name {
				byRegion[candidate.Region()] = append(byRegion[candidate.Region()], candidate)
			}
		}
		for region, outlets := range byRegion {
			usual := described.Others
			if region != "" {
				usual = selection.mostCommon(outlets)
				described.Regions[region] = usual
			}
			for _, candidate := range outlets {
				if use := selection.UseOf(candidate); use != usual {
					described.Nodes[candidate.Label()] = use
				}
			}
		}
		// 整个客户端只有一个出口，没有地区可言
		if len(byRegion[""]) == 1 && len(byRegion) == 1 && byRegion[""][0].Kind == outlet.KindLocalProxy {
			described.Others = selection.UseOf(byRegion[""][0])
			clear(described.Nodes)
		}
		scope.Sources[name] = described
	}
	return scope
}

// CanUseDirect 表示服务可能使用直连，包括由用户手动选定。
func (selection Selection) CanUseDirect() bool {
	return slices.ContainsFunc(slices.Concat(selection.Automatic, selection.Manual), func(selector outlet.Selector) bool { return selector.Source == outlet.DirectName })
}
