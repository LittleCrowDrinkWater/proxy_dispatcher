package outlet

import (
	"strings"

	"proxy_dispatcher/internal/region"
)

// DirectName 是内置直连出口的名称，同时也是它的来源名称。
const DirectName = "direct"

// Outlet 的 Name 与 mihomo 中的代理名称完全一致，切换时直接使用。
type Outlet struct {
	Name   string
	Source string
	Kind   Kind
}

// Label 是节点自己的名称，不带来源。
func (outlet Outlet) Label() string {
	return strings.TrimPrefix(outlet.Name, outlet.Source+"/")
}

// Region 是从名称认出的国家或地区代码，认不出时为空。
func (outlet Outlet) Region() string {
	if outlet.Kind != KindNode {
		return ""
	}
	return region.Of(outlet.Label())
}
