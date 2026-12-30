package settings

// SourceKind 说明来源的内容从哪里来。
type SourceKind string

const (
	SourceKindAddress    SourceKind = "address"
	SourceKindFile       SourceKind = "file"
	SourceKindLinks      SourceKind = "links"
	SourceKindLocalProxy SourceKind = "local_proxy"
	// SourceKindClient 是能提供节点列表的客户端，只能写在配置文件里
	SourceKindClient SourceKind = "client"
)
