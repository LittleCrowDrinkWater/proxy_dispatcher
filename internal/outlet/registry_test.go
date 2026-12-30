package outlet

import (
	"fmt"
	"slices"
	"testing"
)

func newTestRegistry(test *testing.T) *Registry {
	test.Helper()
	registry := NewRegistry()
	for _, added := range []Outlet{
		{Name: DirectName, Source: DirectName, Kind: KindDirect},
		{Name: "airport/日本 01", Source: "airport", Kind: KindNode},
		{Name: "airport/美国 01", Source: "airport", Kind: KindNode},
		{Name: "airport/台湾 01", Source: "airport", Kind: KindNode},
		{Name: "ninja", Source: "ninja", Kind: KindLocalProxy},
	} {
		if err := registry.Add(added); err != nil {
			test.Fatal(err)
		}
	}
	return registry
}

func parseAll(test *testing.T, texts ...string) []Selector {
	test.Helper()
	var selectors []Selector
	for _, text := range texts {
		selector, err := ParseSelector(text)
		if err != nil {
			test.Fatal(err)
		}
		selectors = append(selectors, selector)
	}
	return selectors
}

func candidateNames(test *testing.T, registry *Registry, texts ...string) []string {
	test.Helper()
	var names []string
	for _, candidate := range registry.Candidates(parseAll(test, texts...), nil) {
		names = append(names, candidate.Name)
	}
	return names
}

func TestManualSelectorsMarkAndAddCandidates(test *testing.T) {
	registry := newTestRegistry(test)
	var described []string
	for _, candidate := range registry.Candidates(parseAll(test, "airport"), parseAll(test, "airport:台湾", "direct")) {
		described = append(described, fmt.Sprintf("%s %d %t", candidate.Name, candidate.Tier, candidate.IsManualOnly))
	}
	expected := []string{"airport/日本 01 0 false", "airport/美国 01 0 false", "airport/台湾 01 0 true", "direct 2 true"}
	if !slices.Equal(described, expected) {
		test.Fatalf("expected %v, got %v", expected, described)
	}
}

func TestCandidatesFollowSelectorOrderWithoutDuplicates(test *testing.T) {
	registry := newTestRegistry(test)
	cases := map[string]struct {
		selectors []string
		expected  []string
	}{
		"whole source":            {[]string{"ninja", "airport"}, []string{"ninja", "airport/日本 01", "airport/美国 01", "airport/台湾 01"}},
		"pattern":                 {[]string{"direct", "airport:美国|日本"}, []string{"direct", "airport/日本 01", "airport/美国 01"}},
		"overlap keeps first":     {[]string{"airport:美国", "airport"}, []string{"airport/美国 01", "airport/日本 01", "airport/台湾 01"}},
		"source name not matched": {[]string{"airport:airport"}, nil},
		"unknown source":          {[]string{"missing"}, nil},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			if actual := candidateNames(test, registry, testCase.selectors...); !slices.Equal(actual, testCase.expected) {
				test.Fatalf("expected %v, got %v", testCase.expected, actual)
			}
		})
	}
}

func TestRegistryRejectsDuplicateNames(test *testing.T) {
	registry := newTestRegistry(test)
	if err := registry.Add(Outlet{Name: "ninja", Source: "other"}); err == nil {
		test.Fatal("expected a duplicate name to be rejected")
	}
}

func TestReplaceSourceKeepsOtherSourcesAndIsAtomic(test *testing.T) {
	registry := newTestRegistry(test)
	if err := registry.ReplaceSource("airport", []Outlet{{Name: "airport/韩国 01", Source: "airport"}}); err != nil {
		test.Fatal(err)
	}
	if actual := candidateNames(test, registry, "airport", "ninja"); !slices.Equal(actual, []string{"airport/韩国 01", "ninja"}) {
		test.Fatalf("unexpected outlets after replacement: %v", actual)
	}
	conflicting := []Outlet{{Name: "airport/new", Source: "airport"}, {Name: "ninja", Source: "airport"}}
	if err := registry.ReplaceSource("airport", conflicting); err == nil {
		test.Fatal("expected a conflicting replacement to be rejected")
	}
	if actual := candidateNames(test, registry, "airport"); !slices.Equal(actual, []string{"airport/韩国 01"}) {
		test.Fatalf("a rejected replacement changed the registry: %v", actual)
	}
}

func TestParseSelectorRejectsInvalidText(test *testing.T) {
	for _, text := range []string{"", ":日本", "airport:", "airport:["} {
		if _, err := ParseSelector(text); err == nil {
			test.Errorf("expected %q to be rejected", text)
		}
	}
}
