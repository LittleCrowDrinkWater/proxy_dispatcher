package settings

import (
	"net/url"
	"path/filepath"
	"strings"
)

// AddedSource 是用户在页面上添加的来源。Value 是订阅地址时等同于密码，不能写进日志，也不返回给页面。
type AddedSource struct {
	Name  string     `json:"name"`
	Kind  SourceKind `json:"kind"`
	Value string     `json:"value"`
	// BypassProcesses 是添加时找到的客户端程序。以后它比本程序晚启动时，仍然知道哪些流量不能送回去
	BypassProcesses []string `json:"bypass_processes,omitempty"`
}

// Settings 换成写在配置文件里的形式，内容不能使用时返回 Problem。
func (added AddedSource) Settings() (SourceSettings, error) {
	converted := SourceSettings{Name: added.Name, Type: SourceTypeSubscription, Exclude: defaultExclude}
	if !IsSourceName(added.Name) {
		return converted, ProblemSourceNameInvalid
	}
	value := strings.TrimSpace(added.Value)
	switch added.Kind {
	case SourceKindAddress:
		if parsed, err := url.Parse(value); err != nil || !isWebAddress(parsed) {
			return converted, ProblemAddressInvalid
		}
		converted.URL = value
	case SourceKindFile:
		// 资源管理器的「复制为路径」会带上引号
		value = strings.Trim(value, `"`)
		if !filepath.IsAbs(value) {
			return converted, ProblemPathInvalid
		}
		converted.Path = value
	case SourceKindLinks:
		converted.Links = strings.Fields(value)
		if len(converted.Links) == 0 {
			return converted, ProblemNoNodes
		}
	case SourceKindLocalProxy:
		if !strings.Contains(value, "://") {
			value = "socks5://" + value
		}
		if _, err := ParseEndpoint(value); err != nil {
			return converted, ProblemEndpointInvalid
		}
		converted.Type, converted.Exclude = SourceTypeLocalProxy, ""
		converted.Endpoint, converted.BypassProcesses = value, added.BypassProcesses
	default:
		return converted, ProblemSourceKindInvalid
	}
	return converted, nil
}
