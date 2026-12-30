package settings

import (
	"slices"

	"proxy_dispatcher/internal/outlet"
)

// DefaultMatch 写在 match 中表示接收其他服务都没有匹配到的流量。
const DefaultMatch = "default"

type ServiceSettings struct {
	Name    string   `yaml:"name"`
	Match   []string `yaml:"match"`
	Policy  Policy   `yaml:"policy"`
	Outlets []string `yaml:"outlets"`
	// ManualOnly 中的出口只能由用户手动选定，不参与自动切换
	ManualOnly []string `yaml:"manual_only"`
}

func (service ServiceSettings) IsDefault() bool {
	return slices.Contains(service.Match, DefaultMatch)
}

func (service ServiceSettings) Domains() []string {
	return slices.DeleteFunc(slices.Clone(service.Match), func(match string) bool { return match == DefaultMatch })
}

func (service ServiceSettings) Selectors() ([]outlet.Selector, error) {
	return parseSelectors(service.Outlets)
}

func (service ServiceSettings) ManualSelectors() ([]outlet.Selector, error) {
	return parseSelectors(service.ManualOnly)
}

func parseSelectors(texts []string) ([]outlet.Selector, error) {
	selectors := make([]outlet.Selector, 0, len(texts))
	for _, text := range texts {
		selector, err := outlet.ParseSelector(text)
		if err != nil {
			return nil, err
		}
		selectors = append(selectors, selector)
	}
	return selectors, nil
}
