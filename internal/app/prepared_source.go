package app

import (
	"slices"

	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/source"
)

// preparedSource 是一个可以使用的来源，以及它要写进 mihomo 配置的内容。
type preparedSource struct {
	source.Source
	configured   settings.SourceSettings
	contribution source.Contribution
}

func (prepared *preparedSource) hasNodeList() bool {
	return prepared.contribution.Provider != nil
}

func findSource(sources []*preparedSource, name string) *preparedSource {
	index := slices.IndexFunc(sources, func(prepared *preparedSource) bool { return prepared.Name() == name })
	if index < 0 {
		return nil
	}
	return sources[index]
}
