package app

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
)

func newServiceSettings(directory string) *settings.Settings {
	return &settings.Settings{DataDir: directory, Services: []settings.ServiceSettings{
		{Name: "claude", Match: []string{"claude.ai"}, Policy: settings.PolicySticky, Outlets: []string{"direct"}},
		{Name: "global", Match: []string{settings.DefaultMatch}, Policy: settings.PolicyPreferOrder, Outlets: []string{"direct"}},
	}}
}

func TestDamagedServiceSettingsAreKeptAside(test *testing.T) {
	for _, damaged := range []string{`{"added":["video"`, `{"added":["trailing space "]}`, `{"changes":{"global":{"policy":"often"}}}`, `{"changes":{"global":{"sensitivity":"extreme"}}}`} {
		path := filepath.Join(test.TempDir(), "services.json")
		if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
			test.Fatal(err)
		}
		store, err := loadServices(path, newServiceSettings(""))
		if err != nil || len(store.list()) != 2 {
			test.Fatalf("unexpected services, %v", err)
		}
		if copied, err := os.ReadFile(store.damagedCopy); err != nil || string(copied) != damaged {
			test.Errorf("the damaged content was not kept: %q, %v", copied, err)
		}
	}
}

func TestAddedServicesStartLikeTheDefaultService(test *testing.T) {
	path := filepath.Join(test.TempDir(), "services.json")
	configured := newServiceSettings("")
	store, err := loadServices(path, configured)
	if err != nil {
		test.Fatal(err)
	}
	if err := store.save(store.current().withChange("global", scope.Change{Policy: settings.PolicyLowestLatency})); err != nil {
		test.Fatal(err)
	}
	if err := store.save(store.withAdded("video")); err != nil {
		test.Fatal(err)
	}
	if err := store.save(store.current().withChange("global", scope.Change{})); err != nil {
		test.Fatal(err)
	}
	store, err = loadServices(path, configured)
	if err != nil {
		test.Fatal(err)
	}
	added, exists := store.find("video")
	plan, err := store.resolve(added)
	if !exists || err != nil || plan.Policy != settings.PolicyLowestLatency || !plan.Selection.CanUseDirect() || added.IsDefault() || len(added.Domains()) != 0 {
		test.Errorf("unexpected service %+v with policy %q, %v", added, plan.Policy, err)
	}
	for name, expected := range map[string]error{"Global": scope.ProblemNameTaken, "VIDEO": scope.ProblemNameTaken, "视频": scope.ProblemNameInvalid, "": scope.ProblemNameInvalid, "music": nil} {
		if err := store.checkName(name); !errors.Is(err, expected) {
			test.Errorf("%q: unexpected result %v", name, err)
		}
	}
	// 之后在配置文件里写了同名的服务
	configured.Services = append(configured.Services, settings.ServiceSettings{Name: "Video", Match: []string{"video.test"}, Policy: settings.PolicySticky, Outlets: []string{"direct"}})
	if store, err = loadServices(path, configured); err != nil || len(store.list()) != 3 {
		test.Errorf("the configured service does not replace the added one: %+v, %v", store.list(), err)
	}
}

func TestRenamedServiceKeepsItsSettings(test *testing.T) {
	path := filepath.Join(test.TempDir(), "services.json")
	store, err := loadServices(path, newServiceSettings(""))
	if err != nil {
		test.Fatal(err)
	}
	for _, name := range []string{"video", "music"} {
		if err := store.save(store.withAdded(name)); err != nil {
			test.Fatal(err)
		}
	}
	if err := store.save(store.current().withChange("video", scope.Change{Policy: settings.PolicyLowestLatency})); err != nil {
		test.Fatal(err)
	}
	for _, attempt := range []struct {
		name, renamed string
		expected      error
	}{
		{"video", "films", nil}, {"video", "Video", nil}, {"video", "video", nil},
		{"video", "MUSIC", scope.ProblemNameTaken}, {"video", "claude", scope.ProblemNameTaken}, {"video", "电影", scope.ProblemNameInvalid},
		{"global", "films", scope.ProblemConfigured}, {"games", "films", status.ErrUnknownService},
	} {
		if err := store.checkRename(attempt.name, attempt.renamed); !errors.Is(err, attempt.expected) {
			test.Errorf("%s to %s: unexpected result %v", attempt.name, attempt.renamed, err)
		}
	}
	previous := store.current()
	if err := store.save(previous.withRenamed("video", "films")); err != nil {
		test.Fatal(err)
	}
	if store, err = loadServices(path, newServiceSettings("")); err != nil {
		test.Fatal(err)
	}
	services := store.list()
	if plan, err := store.resolve(services[2]); err != nil || services[2].Name != "films" || services[3].Name != "music" || plan.Policy != settings.PolicyLowestLatency {
		test.Errorf("unexpected services %+v with policy %q, %v", services, plan.Policy, err)
	}
	if _, remains := store.current().Changes["video"]; remains || previous.Added[0] != "video" {
		test.Error("the old name remains or the previous settings were changed")
	}
}

func TestSensitivityIsRestoredAfterARestart(test *testing.T) {
	path := filepath.Join(test.TempDir(), "services.json")
	store, err := loadServices(path, newServiceSettings(""))
	if err != nil {
		test.Fatal(err)
	}
	for _, step := range []struct {
		change   scope.Change
		expected settings.Sensitivity
		saved    int
	}{
		{scope.Change{}, settings.SensitivityStandard, 0},
		{scope.Change{Sensitivity: settings.SensitivityLow}, settings.SensitivityLow, 1},
		{scope.Change{Policy: settings.PolicySticky, Sensitivity: settings.SensitivityHigh}, settings.SensitivityHigh, 1},
		// 选回标准就等于没有改过
		{scope.Change{Sensitivity: settings.SensitivityStandard}, settings.SensitivityStandard, 0},
	} {
		if err := store.save(store.current().withChange("global", step.change)); err != nil {
			test.Fatal(err)
		}
		if store, err = loadServices(path, newServiceSettings("")); err != nil {
			test.Fatal(err)
		}
		global, _ := store.find("global")
		if plan, err := store.resolve(global); err != nil || plan.Sensitivity != step.expected || len(store.current().Changes) != step.saved {
			test.Errorf("unexpected sensitivity %q for %+v, %v", plan.Sensitivity, store.current().Changes, err)
		}
	}
}

func TestOnlyCheckedServicesCarryClaude(test *testing.T) {
	store, err := loadServices(filepath.Join(test.TempDir(), "services.json"), newServiceSettings(""))
	if err != nil {
		test.Fatal(err)
	}
	expect := func(moment string, canGlobalCarry bool) {
		test.Helper()
		services, err := store.routingServices()
		if err != nil || !services[0].CanCarryClaude || services[1].CanCarryClaude != canGlobalCarry {
			test.Errorf("%s: unexpected services %+v, %v", moment, services, err)
		}
	}
	expect("configured", false)
	for direct, canCarry := range map[scope.DirectUse]bool{scope.DirectNever: true, scope.DirectManual: false, scope.DirectLast: false} {
		if err := store.save(store.current().withChange("global", scope.Change{Scope: &scope.Scope{Direct: direct}})); err != nil {
			test.Fatal(err)
		}
		expect(string(direct), canCarry)
	}
}

func TestRefusedServicesAreRolledBack(test *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusBadRequest) }))
	defer core.Close()
	directory := test.TempDir()
	dispatcher := NewDispatcher(newServiceSettings(directory), slog.New(slog.NewTextHandler(test.Output(), nil)))
	dispatcher.controller = mihomo.NewController(core.URL, "")
	var err error
	if dispatcher.services, err = loadServices(filepath.Join(directory, "services.json"), dispatcher.settings); err != nil {
		test.Fatal(err)
	}
	if dispatcher.pageRules, err = loadPageRules(directory, routing.Checker{}); err != nil {
		test.Fatal(err)
	}
	rules := []routing.Rule{{Kind: routing.KindSite, Value: "video.test", Action: routing.ActionService, Service: "video"}}
	if err := errors.Join(dispatcher.services.save(dispatcher.services.withAdded("video")), dispatcher.pageRules.save(rules), dispatcher.useServices(), dispatcher.writeConfig()); err != nil {
		test.Fatal(err)
	}
	before, err := os.ReadFile(dispatcher.options.ConfigPath)
	if err != nil {
		test.Fatal(err)
	}
	renamed := dispatcher.services.current().withRenamed("video", "films")
	if err := dispatcher.replaceServices(test.Context(), renamed, routing.Retarget(rules, "video", "films")); err == nil {
		test.Fatal("the refusal was not reported")
	}
	after, err := os.ReadFile(dispatcher.options.ConfigPath)
	if err != nil || string(after) != string(before) || dispatcher.services.list()[2].Name != "video" || !slices.Equal(dispatcher.pageRules.list(), rules) {
		test.Errorf("the refused name remains, %v", err)
	}
	if reloaded, err := loadPageRules(directory, routing.Checker{}); err != nil || !slices.Equal(reloaded.list(), rules) {
		test.Errorf("the rules follow the refused name after a restart, %v", err)
	}
}

func TestConfiguredServicesCanBeDeleted(test *testing.T) {
	path := filepath.Join(test.TempDir(), "services.json")
	configured := newServiceSettings("")
	configured.Services = append(configured.Services, settings.ServiceSettings{Name: "work", Match: []string{"work.test"}, Policy: settings.PolicySticky, Outlets: []string{"direct"}})
	store, err := loadServices(path, configured)
	if err != nil {
		test.Fatal(err)
	}
	for name, expected := range map[string]error{"work": nil, "global": scope.ProblemDefault, "claude": scope.ProblemRegionLimited, "games": status.ErrUnknownService} {
		if err := store.checkDeletion(name); !errors.Is(err, expected) {
			test.Errorf("%s: expected %v, got %v", name, expected, err)
		}
	}
	if err := store.save(store.withAdded("video")); err != nil {
		test.Fatal(err)
	}
	if err := store.save(store.without("work")); err != nil {
		test.Fatal(err)
	}
	if err := store.checkRename("video", "Work"); !errors.Is(err, scope.ProblemNameTaken) {
		test.Errorf("the name of a deleted service must stay reserved, got %v", err)
	}
	if err := store.checkDeletion("work"); !errors.Is(err, status.ErrUnknownService) {
		test.Errorf("a service is deleted only once, got %v", err)
	}
	// 后来在配置文件里把它改成了负责 Claude 的服务
	configured.Services[2].Match = []string{"claude.ai"}
	if store, err = loadServices(path, configured); err != nil {
		test.Fatal(err)
	}
	if _, exists := store.find("work"); !exists || len(store.removed()) != 0 {
		test.Error("a service that checks regions must not stay deleted")
	}
}
