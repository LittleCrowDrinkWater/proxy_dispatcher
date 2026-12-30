package systemproxy

// 取值与 Windows 定义的连接方式相同，可以同时启用多种
const (
	flagDirect = 1
	flagProxy  = 2
)

// Settings 是当前用户的系统代理设置。不包含自动配置脚本的地址，因为本程序只停用脚本，不改动它的地址。
type Settings struct {
	Flags  uint32 `json:"flags"`
	Server string `json:"server"`
	Bypass string `json:"bypass"`
}

// activeServer 返回正在生效的代理地址，没有启用代理时为空。
func (settings Settings) activeServer() string {
	if settings.Flags&flagProxy == 0 {
		return ""
	}
	return settings.Server
}

func (settings Settings) withoutProxy() Settings {
	settings.Flags = settings.Flags&^flagProxy | flagDirect
	return settings
}
