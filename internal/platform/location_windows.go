package platform

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

const locationConsent = `SOFTWARE\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\location`

// CanUseLocation 表示桌面程序能不能使用 Windows 的定位。整台电脑、当前用户和桌面程序各有一个开关，都打开才行。
func CanUseLocation() (bool, error) {
	for _, place := range []struct {
		hive registry.Key
		path string
	}{{registry.LOCAL_MACHINE, locationConsent}, {registry.CURRENT_USER, locationConsent}, {registry.CURRENT_USER, locationConsent + `\NonPackaged`}} {
		key, err := registry.OpenKey(place.hive, place.path, registry.QUERY_VALUE)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("read the location settings: %w", err)
		}
		value, _, err := key.GetStringValue("Value")
		key.Close()
		if err != nil && !errors.Is(err, registry.ErrNotExist) {
			return false, fmt.Errorf("read the location settings: %w", err)
		}
		if value == "Deny" {
			return false, nil
		}
	}
	return true, nil
}
