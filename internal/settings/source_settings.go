package settings

type SourceSettings struct {
	Name string     `yaml:"name"`
	Type SourceType `yaml:"type"`

	URL     string   `yaml:"url"`
	Path    string   `yaml:"path"`
	Links   []string `yaml:"links"`
	Exclude string   `yaml:"exclude"`

	Endpoint        string   `yaml:"endpoint"`
	BypassProcesses []string `yaml:"bypass_processes"`
	TunAdapter      string   `yaml:"tun_adapter"`

	Client        ClientKind `yaml:"client"`
	ClientAddress string     `yaml:"client_address"`

	Launch LaunchSettings `yaml:"launch"`
}

// HasNodes 表示该来源可能包含多个节点，可以按名称筛选。
func (source SourceSettings) HasNodes() bool {
	return source.Type == SourceTypeSubscription || source.Client != ""
}

func (source SourceSettings) Kind() SourceKind {
	switch {
	case source.URL != "":
		return SourceKindAddress
	case source.Path != "":
		return SourceKindFile
	case source.Type == SourceTypeSubscription:
		return SourceKindLinks
	case source.Client != "":
		return SourceKindClient
	default:
		return SourceKindLocalProxy
	}
}
