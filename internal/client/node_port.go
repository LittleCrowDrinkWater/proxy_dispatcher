package client

// NodePort 是客户端为单个节点开放的 SOCKS5 端口，只监听 127.0.0.1。
type NodePort struct {
	Name     string
	Port     int
	Username string
	Password string
}
