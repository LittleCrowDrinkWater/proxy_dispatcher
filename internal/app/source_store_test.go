package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
)

func namesOf(sources []settings.SourceSettings) []string {
	var names []string
	for _, source := range sources {
		names = append(names, source.Name)
	}
	return names
}

func newAddedSource(name string) settings.AddedSource {
	return settings.AddedSource{Name: name, Kind: settings.SourceKindAddress, Value: "https://example.com/" + name}
}

func TestAddedSourcesAreRestored(test *testing.T) {
	path := filepath.Join(test.TempDir(), "sources.json")
	configured := []settings.SourceSettings{{Name: "ninja"}}
	store, err := loadSources(path, configured)
	if err != nil {
		test.Fatal(err)
	}
	for _, name := range []string{"airport", "links"} {
		if err := store.save(store.with(newAddedSource(name))); err != nil {
			test.Fatal(err)
		}
	}
	replaced := newAddedSource("airport")
	replaced.Value = "https://example.com/moved"
	if err := store.save(store.with(replaced)); err != nil {
		test.Fatal(err)
	}
	restored, err := loadSources(path, configured)
	if err != nil || !slices.Equal(namesOf(restored.list()), []string{"ninja", "airport", "links"}) || restored.list()[1].URL != replaced.Value {
		test.Errorf("unexpected sources %+v, %v", restored.list(), err)
	}
	// 配置文件里后来写了同名的来源
	restored, err = loadSources(path, append(configured, settings.SourceSettings{Name: "Airport"}))
	if err != nil || !slices.Equal(namesOf(restored.list()), []string{"ninja", "Airport", "links"}) {
		test.Errorf("unexpected sources %v, %v", namesOf(restored.list()), err)
	}
	if err := store.save(store.without("airport")); err != nil || !slices.Equal(namesOf(store.list()), []string{"ninja", "links"}) {
		test.Errorf("unexpected sources %v, %v", namesOf(store.list()), err)
	}
}

func TestSourceNamesAreUnique(test *testing.T) {
	store := &sourceStore{configured: []settings.SourceSettings{{Name: "ninja"}}, added: []settings.AddedSource{newAddedSource("airport")}}
	for name, expected := range map[string]error{"NINJA": settings.ProblemSourceNameTaken, "Airport": settings.ProblemSourceNameTaken, "a b": settings.ProblemSourceNameInvalid, "other": nil} {
		if err := store.checkName(name); !errors.Is(err, expected) {
			test.Errorf("%s: expected %v, got %v", name, expected, err)
		}
	}
	for name, expected := range map[string]error{"ninja": settings.ProblemSourceConfigured, "other": settings.ProblemSourceUnknown, "airport": nil} {
		if _, err := store.findAdded(name); !errors.Is(err, expected) {
			test.Errorf("%s: expected %v, got %v", name, expected, err)
		}
	}
	for len(store.list()) < sourceLimit {
		store.added = append(store.added, newAddedSource("source_"+string(rune('a'+len(store.added)))))
	}
	if err := store.checkName("other"); !errors.Is(err, settings.ProblemTooManySources) {
		test.Errorf("unexpected error %v", err)
	}
}

func TestDamagedSourcesAreKeptAside(test *testing.T) {
	for _, damaged := range []string{`[{"name":"airport"`, `[{"name":"../airport","kind":"address","value":"https://example.com"}]`, `[{"name":"airport","kind":"unknown"}]`} {
		path := filepath.Join(test.TempDir(), "sources.json")
		if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
			test.Fatal(err)
		}
		store, err := loadSources(path, nil)
		if err != nil || len(store.list()) != 0 {
			test.Fatalf("unexpected sources %+v, %v", store, err)
		}
		if copied, err := os.ReadFile(store.damagedCopy); err != nil || string(copied) != damaged {
			test.Errorf("the damaged content was not kept: %q, %v", copied, err)
		}
	}
}

func TestSourcesAreAddedToAndRemovedFromServices(test *testing.T) {
	custom := scope.Change{Policy: settings.PolicySticky, Scope: &scope.Scope{Direct: scope.DirectNever, Sources: map[string]scope.SourceScope{"ninja": {Others: scope.UseManual}}}}
	saved := savedServices{Changes: map[string]scope.Change{"claude": custom}}
	added := saved.withSource("global", "airport").withSource("claude", "airport")
	if global := added.Changes["global"]; global.Scope.Direct != scope.DirectAsConfigured || len(global.Scope.Sources) != 1 || !global.IsValid() {
		test.Errorf("other parts of the service were changed: %+v", global.Scope)
	}
	claude := added.Changes["claude"]
	if claude.Policy != settings.PolicySticky || claude.Scope.Direct != scope.DirectNever || claude.Scope.Sources["ninja"].Others != scope.UseManual || claude.Scope.Sources["airport"].Others != scope.UseAutomatic {
		test.Errorf("unexpected change %+v", claude)
	}
	if len(custom.Scope.Sources) != 1 {
		test.Error("the saved settings were modified in place")
	}
	removed := added.withoutSource("airport")
	if _, isChanged := removed.Changes["global"]; isChanged || len(removed.Changes["claude"].Scope.Sources) != 1 || removed.Changes["claude"].Policy != settings.PolicySticky {
		test.Errorf("unexpected services %+v", removed.Changes)
	}
}
