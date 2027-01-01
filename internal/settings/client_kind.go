package settings

// ClientKind 是本程序认识的代理客户端，能通过它的本地接口取得节点列表。
type ClientKind string

const (
	ClientNinja  ClientKind = "ninja"
	ClientNinja2 ClientKind = "ninja2"
)

// Ninja 2 的脚本在本机为排序后的节点逐一分配端口，范围不能和调度器重合。
const (
	Ninja2FirstPort = 28651
	Ninja2MaxNodes  = 128
)

func isNinja2Port(port int) bool {
	return port >= Ninja2FirstPort && port < Ninja2FirstPort+Ninja2MaxNodes
}
