package status

type SystemProxyState string

const (
	SystemProxyOff SystemProxyState = "off"
	SystemProxyOn  SystemProxyState = "on"
	// SystemProxyReplaced 表示本程序打开之后，又被用户或其他程序改掉
	SystemProxyReplaced SystemProxyState = "replaced"
	// SystemProxyUnavailable 表示当前系统不支持，或者读取设置失败
	SystemProxyUnavailable SystemProxyState = "unavailable"
)
