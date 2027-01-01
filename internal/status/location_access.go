package status

// LocationAccess 说明桌面程序能不能使用 Windows 的定位。
type LocationAccess string

const (
	LocationOn          LocationAccess = "on"
	LocationOff         LocationAccess = "off"
	LocationUnsupported LocationAccess = "unsupported"
)
