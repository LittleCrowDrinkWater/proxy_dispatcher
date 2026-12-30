package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/routing"
)

func TestDamagedPageRulesAreKeptAside(test *testing.T) {
	directory := test.TempDir()
	path := filepath.Join(directory, "page_rules.json")
	if err := os.WriteFile(path, []byte(`[{"kind":"site"`), 0o600); err != nil {
		test.Fatal(err)
	}
	store, err := loadPageRules(directory, routing.Checker{})
	if err != nil || len(store.list()) != 0 {
		test.Fatalf("unexpected rules %v, %v", store, err)
	}
	if copied, err := os.ReadFile(store.damagedCopy); err != nil || string(copied) != `[{"kind":"site"` {
		test.Errorf("the damaged content was not kept: %q, %v", copied, err)
	}
}

func TestEveryRuleFileIsWrittenBeforeEachStart(test *testing.T) {
	directory := test.TempDir()
	store, err := loadPageRules(directory, routing.Checker{Services: []routing.Service{{Name: "global"}}})
	if err != nil {
		test.Fatal(err)
	}
	if err := store.save([]routing.Rule{{Kind: routing.KindSite, Value: "a.com", Action: routing.ActionDirect}}); err != nil {
		test.Fatal(err)
	}
	for range 2 {
		if err := store.writeAll(); err != nil {
			test.Fatal(err)
		}
		for _, set := range store.sets {
			content, err := os.ReadFile(filepath.Join(directory, mihomo.RuleSetPath(set.Name)))
			if err != nil || strings.Contains(string(content), "a.com") != (set.Name == "page_site_direct") {
				test.Errorf("%s holds %q, %v", set.Name, content, err)
			}
		}
		// 用户清理数据目录后，内核重新启动时仍然需要它们
		if err := os.RemoveAll(filepath.Join(directory, mihomo.RuleSetDirectory)); err != nil {
			test.Fatal(err)
		}
	}
}
