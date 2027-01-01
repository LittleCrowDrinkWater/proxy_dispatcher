package web

import (
	"context"
	"fmt"
	"strings"
	"time"

	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/transfer"
)

// fakeBackend 记录收到的操作，并返回预先设定的错误。
type fakeBackend struct {
	calls []string
	err   error
}

func (fake *fakeBackend) record(format string, values ...any) error {
	fake.calls = append(fake.calls, fmt.Sprintf(format, values...))
	return fake.err
}

func (fake *fakeBackend) Snapshot() status.Snapshot {
	return status.Snapshot{Phase: status.PhaseRunning, ListenPort: 17900}
}

func (fake *fakeBackend) Traffic() status.Traffic {
	return status.Traffic{Samples: []status.TrafficSample{}, DownloadTotal: 42}
}

func (fake *fakeBackend) Logs(after int64) []status.LogEntry {
	_ = fake.record("logs after %d", after)
	return []status.LogEntry{}
}

func (fake *fakeBackend) Connections(context.Context) ([]status.Connection, error) {
	return []status.Connection{{ID: "1", Route: status.Route{Service: "global", Outlet: "ninja"}}}, fake.err
}

func (fake *fakeBackend) Rules(context.Context) ([]status.Rule, error) {
	return []status.Rule{{Kind: "Match", Service: "global"}}, fake.err
}

func (fake *fakeBackend) PageRules() ([]routing.CheckedRule, error) {
	return []routing.CheckedRule{{Rule: routing.Rule{Kind: routing.KindSite, Value: "example.com", Action: routing.ActionDirect}}}, fake.err
}

func (fake *fakeBackend) SavePageRule(_ context.Context, rule routing.Rule) error {
	return fake.record("save %s %s to %s %s", rule.Kind, rule.Value, rule.Action, rule.Service)
}

func (fake *fakeBackend) DeletePageRule(_ context.Context, kind routing.Kind, value string) error {
	return fake.record("delete %s %s", kind, value)
}

func (fake *fakeBackend) DeletePageRules(context.Context) error {
	return fake.record("delete every rule")
}

func (fake *fakeBackend) ServiceSettings() ([]status.ServiceSettings, error) {
	return []status.ServiceSettings{{Name: "global", Policy: "sticky"}}, fake.err
}

func (fake *fakeBackend) Preferences() (status.Preferences, error) {
	return status.Preferences{Values: settings.Preferences{ListenPort: 17950}}, fake.err
}

func (fake *fakeBackend) SavePreferences(_ context.Context, values settings.Preferences) error {
	return fake.record("ports %d and %d", values.ListenPort, values.WebPort)
}

func (fake *fakeBackend) MeasureSpeed(_ context.Context, outletName string) error {
	return fake.record("measure %s", outletName)
}

func (fake *fakeBackend) ResetPreferences(context.Context) error {
	return fake.record("reset settings")
}

func (fake *fakeBackend) ChangeService(_ context.Context, name string, change scope.Change) error {
	return fake.record("change %s to %q with scope %t", name, change.Policy, change.Scope != nil)
}

func (fake *fakeBackend) AddService(_ context.Context, name string) error {
	return fake.record("add %s", name)
}

func (fake *fakeBackend) RenameService(_ context.Context, name, renamed string) error {
	return fake.record("rename %s to %s", name, renamed)
}

func (fake *fakeBackend) DeleteService(_ context.Context, name string) error {
	return fake.record("remove %s", name)
}

func (fake *fakeBackend) SelectOutlet(_ context.Context, service, outletName string) error {
	return fake.record("select %s %s", service, outletName)
}

func (fake *fakeBackend) ReleaseOutlet(_ context.Context, service string) error {
	return fake.record("release %s", service)
}

func (fake *fakeBackend) SetSourceOrder(_ context.Context, order []string) error {
	return fake.record("order %s", strings.Join(order, " "))
}

func (fake *fakeBackend) AddSource(_ context.Context, added settings.AddedSource, services []string) error {
	return fake.record("add source %s %s %s for %s", added.Name, added.Kind, added.Value, strings.Join(services, " "))
}

func (fake *fakeBackend) ChangeSource(_ context.Context, name, value string) error {
	return fake.record("change source %s to %s", name, value)
}

func (fake *fakeBackend) UpdateSource(_ context.Context, name string) error {
	return fake.record("update source %s", name)
}

func (fake *fakeBackend) DeleteSource(_ context.Context, name string) error {
	return fake.record("delete source %s", name)
}

func (fake *fakeBackend) Program() (status.Program, error) {
	return status.Program{Version: "v1.2.0", Autostart: status.Autostart{State: status.AutostartOff}}, fake.err
}

func (fake *fakeBackend) ExportConfiguration(validity time.Duration) (transfer.File, error) {
	return transfer.File{Format: "example"}, fake.record("export for %s", validity)
}

func (fake *fakeBackend) ImportConfiguration(_ context.Context, file transfer.File) (status.ImportReport, error) {
	return status.ImportReport{StaticSources: []string{"airport"}}, fake.record("import %s", file.Format)
}

func (fake *fakeBackend) SetAutostart(isOn bool) error {
	return fake.record("autostart %t", isOn)
}

func (fake *fakeBackend) LatestRelease(context.Context) (status.Release, error) {
	return status.Release{Version: "v1.3.0", IsNewer: true}, fake.record("look for a new version")
}

func (fake *fakeBackend) StartUpdate(version string) error {
	return fake.record("update to %s", version)
}

func (fake *fakeBackend) Exit() {
	_ = fake.record("exit")
}

func (fake *fakeBackend) SetSystemProxy(_ context.Context, isOn bool) error {
	return fake.record("system proxy %t", isOn)
}

func (fake *fakeBackend) SetTun(_ context.Context, isOn bool) error {
	return fake.record("tun %t", isOn)
}

func (fake *fakeBackend) CloseConnection(_ context.Context, id string) error {
	return fake.record("close %s", id)
}

func (fake *fakeBackend) CloseConnections(context.Context) error {
	return fake.record("close everything")
}

func (fake *fakeBackend) BrowserProtection() (status.BrowserProtection, error) {
	return status.BrowserProtectionOn, fake.err
}

func (fake *fakeBackend) SetBrowserProtection(isOn bool) error {
	return fake.record("browser protection %t", isOn)
}

func (fake *fakeBackend) CheckPrivacy(context.Context) (status.PrivacyReport, error) {
	return status.PrivacyReport{Region: "JP"}, fake.record("check privacy")
}

func (fake *fakeBackend) DescribeAddresses(addresses []string) ([]status.AddressRegion, error) {
	return []status.AddressRegion{{Region: "JP"}}, fake.record("describe %s", strings.Join(addresses, " "))
}

func (fake *fakeBackend) CheckNow(context.Context) error {
	return fake.record("check")
}

func (fake *fakeBackend) VisitSites(_ context.Context, addresses []string) ([]status.SiteResult, error) {
	return []status.SiteResult{{Address: addresses[0], StatusCode: 204}}, fake.record("visit %s", strings.Join(addresses, " "))
}
