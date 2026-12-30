package outlet

type Kind string

const (
	KindNode       Kind = "node"
	KindLocalProxy Kind = "local_proxy"
	KindDirect     Kind = "direct"
)
