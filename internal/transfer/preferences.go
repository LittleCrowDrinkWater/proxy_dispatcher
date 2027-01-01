package transfer

import "proxy_dispatcher/internal/settings"

// Preferences 是设置页里在哪台电脑上都适用的部分。端口、网卡和 DNS 取决于所在的电脑和网络，不包含在内。
type Preferences struct {
	TrayIcon           bool `json:"tray_icon"`
	ChinaDirect        bool `json:"china_direct"`
	ForeignDNSViaProxy bool `json:"foreign_dns_via_proxy"`
	StrictRoute        bool `json:"strict_route"`
}

func PreferencesOf(values settings.Preferences) Preferences {
	return Preferences{
		TrayIcon: values.TrayIcon, ChinaDirect: values.ChinaDirect,
		ForeignDNSViaProxy: values.ForeignDNSViaProxy, StrictRoute: values.StrictRoute,
	}
}

// ApplyTo 保留 values 里属于这台电脑的部分。
func (preferences Preferences) ApplyTo(values settings.Preferences) settings.Preferences {
	values.TrayIcon, values.ChinaDirect = preferences.TrayIcon, preferences.ChinaDirect
	values.ForeignDNSViaProxy, values.StrictRoute = preferences.ForeignDNSViaProxy, preferences.StrictRoute
	return values
}
