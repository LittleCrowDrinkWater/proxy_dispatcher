package routing

// Kind 是规则匹配流量的方式。
type Kind string

const (
	KindSite    Kind = "site"
	KindNetwork Kind = "network"
	KindProgram Kind = "program"
)
