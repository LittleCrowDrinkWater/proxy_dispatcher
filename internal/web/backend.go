package web

import (
	"context"
	"time"

	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/transfer"
)

// Backend 是页面背后的调度程序。
type Backend interface {
	Snapshot() status.Snapshot
	Traffic() status.Traffic
	// Logs 返回序号大于 after 的日志
	Logs(after int64) []status.LogEntry
	Connections(ctx context.Context) ([]status.Connection, error)
	Rules(ctx context.Context) ([]status.Rule, error)
	// PageRules 返回页面上添加的规则
	PageRules() ([]routing.CheckedRule, error)
	// ServiceSettings 返回每个服务现在使用的设置
	ServiceSettings() ([]status.ServiceSettings, error)
	Preferences() (status.Preferences, error)
	Program() (status.Program, error)
	BrowserProtection() (status.BrowserProtection, error)

	// SelectOutlet 让服务固定使用一个出口
	SelectOutlet(ctx context.Context, service, outletName string) error
	// ReleaseOutlet 让服务恢复自动选择
	ReleaseOutlet(ctx context.Context, service string) error
	// SetSourceOrder 改变来源的优先顺序，为空时恢复配置里的顺序
	SetSourceOrder(ctx context.Context, order []string) error
	// AddSource 添加一个来源，services 是可以自动选择它的服务。先确认能用才保存，下载订阅可能需要几十秒
	AddSource(ctx context.Context, added settings.AddedSource, services []string) error
	// ChangeSource 换掉在页面上添加的来源的内容，名称和各服务的用法不变
	ChangeSource(ctx context.Context, name, value string) error
	// UpdateSource 马上重新读取一个订阅
	UpdateSource(ctx context.Context, name string) error
	// DeleteSource 只能删除在页面上添加的来源
	DeleteSource(ctx context.Context, name string) error
	// SavePageRule 添加一条规则，匹配同样流量的规则会被取代
	SavePageRule(ctx context.Context, rule routing.Rule) error
	DeletePageRule(ctx context.Context, kind routing.Kind, value string) error
	// DeletePageRules 删除页面上添加的全部规则，只留下配置里的
	DeletePageRules(ctx context.Context) error
	// ChangeService 改变服务的切换策略和可以使用的出口，内容为空时恢复配置文件里的
	ChangeService(ctx context.Context, name string, change scope.Change) error
	// AddService 添加一个服务，由页面上的规则决定哪些流量使用它
	AddService(ctx context.Context, name string) error
	// RenameService 只能给在页面上添加的服务改名，指向它的规则跟着改
	RenameService(ctx context.Context, name, renamed string) error
	// DeleteService 只能删除在页面上添加的服务
	DeleteService(ctx context.Context, name string) error
	// SavePreferences 保存设置并重新启动代理，现有的连接会断开
	SavePreferences(ctx context.Context, values settings.Preferences) error
	// ResetPreferences 恢复配置文件里的设置
	ResetPreferences(ctx context.Context) error
	// ExportConfiguration 返回能在其他电脑上使用的全部设置，超过 validity 之后不能再导入
	ExportConfiguration(validity time.Duration) (transfer.File, error)
	// ImportConfiguration 用其他电脑导出的设置取代现在的，然后重新启动代理
	ImportConfiguration(ctx context.Context, file transfer.File) (status.ImportReport, error)
	// SetAutostart 打开或关闭登录时自动启动
	SetAutostart(isOn bool) error
	// SetBrowserProtection 禁止或允许浏览器的网页通话功能绕过代理，每次都会等用户在 Windows 的提示里授权
	SetBrowserProtection(isOn bool) error
	// CheckPrivacy 访问公开的检测网站，返回它们能得到的信息
	CheckPrivacy(ctx context.Context) (status.PrivacyReport, error)
	// DescribeAddresses 说明每个 IP 在哪里，不访问网络
	DescribeAddresses(addresses []string) ([]status.AddressRegion, error)
	// LatestRelease 查询 GitHub 上最新的版本
	LatestRelease(ctx context.Context) (status.Release, error)
	// StartUpdate 在后台更新到指定的版本，进度在 Program 里
	StartUpdate(version string) error
	// Exit 结束程序，马上返回，不等收尾完成
	Exit()
	// SetSystemProxy 让系统代理指向本程序，或者恢复原来的设置
	SetSystemProxy(ctx context.Context, isOn bool) error
	// SetTun 打开或关闭 TUN，第一次打开时会等用户在 Windows 的提示里授权
	SetTun(ctx context.Context, isOn bool) error
	// MeasureSpeed 经出口下载约 5 MB，结果在 Snapshot 里
	MeasureSpeed(ctx context.Context, outletName string) error
	CloseConnection(ctx context.Context, id string) error
	// CloseConnections 关闭用户的全部连接
	CloseConnections(ctx context.Context) error
	// CheckNow 立即重新检测全部出口，不等检测结束就返回
	CheckNow(ctx context.Context) error
	// VisitSites 经代理入口访问几个网站
	VisitSites(ctx context.Context, addresses []string) ([]status.SiteResult, error)
}
