package status

import "errors"

// 界面操作可能返回的错误。
var (
	ErrNotReady       = errors.New("the dispatcher is not ready")
	ErrUnknownService = errors.New("unknown service")
	ErrUnknownOutlet  = errors.New("unknown outlet")
	// ErrSpeedUnknown 表示没有测出速度：出口不通，或者测速网站暂时拒绝
	ErrSpeedUnknown     = errors.New("the speed could not be measured")
	ErrOutletNotAllowed = errors.New("the outlet is not a candidate of this service")
	// ErrRegionUnsupported 表示直连所在的地区不能使用这个服务
	ErrRegionUnsupported = errors.New("direct access is in a region the service does not support")
	// ErrSourcesChanged 表示提交的来源与配置不一致，通常是页面打开期间配置改过
	ErrSourcesChanged = errors.New("the sources do not match the configuration")
	ErrInvalidAddress = errors.New("invalid website address")
	// ErrSystemProxyManaged 表示系统接受了写入，但继续使用管理员指定的设置
	ErrSystemProxyManaged = errors.New("the system proxy is managed by an administrator")
	ErrTunUnsupported     = errors.New("the tun is not supported on this system")
	// ErrTunConflict 表示其他程序的虚拟网卡已经接管了流量，两个同时打开会互相争抢
	ErrTunConflict      = errors.New("another tun adapter is active")
	ErrElevationRefused = errors.New("administrator rights were not granted")
)
