package status

// SystemProxy 描述操作系统的代理设置。
type SystemProxy struct {
	State SystemProxyState `json:"state"`
	// Server 是正在生效的代理地址，可能属于其他程序，没有启用时为空
	Server string `json:"server"`
}
