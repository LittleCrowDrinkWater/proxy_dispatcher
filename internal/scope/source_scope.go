package scope

import (
	"maps"
	"slices"

	"proxy_dispatcher/internal/outlet"
)

// SourceScope 是服务对一个来源的节点的用法。单独设置过的节点优先，其次看地区。
type SourceScope struct {
	// Others 用于认不出地区的节点，和保存之后才出现的地区
	Others  Use            `json:"others"`
	Regions map[string]Use `json:"regions"`
	// Nodes 的键是节点自己的名称，不带来源
	Nodes map[string]Use `json:"nodes"`
}

func (source SourceScope) useOf(candidate outlet.Outlet) Use {
	if use, isSet := source.Nodes[candidate.Label()]; isSet {
		return use
	}
	if use, isSet := source.Regions[candidate.Region()]; isSet {
		return use
	}
	return source.Others
}

func (source SourceScope) isValid() bool {
	uses := slices.Concat([]Use{source.Others}, slices.Collect(maps.Values(source.Regions)), slices.Collect(maps.Values(source.Nodes)))
	return !slices.ContainsFunc(uses, func(use Use) bool { return !use.isKnown() })
}
