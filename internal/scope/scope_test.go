package scope

import (
	"slices"
	"strings"
	"testing"

	"proxy_dispatcher/internal/outlet"
)

var (
	sources    = []string{"airport", "ninja", "client"}
	registered = []outlet.Outlet{
		{Name: "direct", Source: "direct", Kind: outlet.KindDirect},
		node("airport", "日本 01"), node("airport", "日本 02"), node("airport", "日本 03 x4"), node("airport", "香港 01"), node("airport", "专线"),
		node("ninja", "V1-日本 A"), node("ninja", "V1-俄罗斯 A"),
		{Name: "client", Source: "client", Kind: outlet.KindLocalProxy},
	}
)

func node(source, label string) outlet.Outlet {
	return outlet.Outlet{Name: source + "/" + label, Source: source, Kind: outlet.KindNode}
}

func selectorsOf(test *testing.T, texts string) []outlet.Selector {
	test.Helper()
	var selectors []outlet.Selector
	for _, text := range strings.Fields(texts) {
		selector, err := outlet.ParseSelector(text)
		if err != nil {
			test.Fatal(err)
		}
		selectors = append(selectors, selector)
	}
	return selectors
}

func describe(selection Selection) []string {
	registry := outlet.NewRegistry()
	for _, candidate := range registered {
		_ = registry.Add(candidate)
	}
	var described []string
	for _, candidate := range registry.Candidates(selection.Automatic, selection.Manual) {
		name := candidate.Name
		if candidate.IsManualOnly {
			name += "*"
		}
		described = append(described, name)
	}
	return described
}

func TestDescribingAConfigurationKeepsItsCandidates(test *testing.T) {
	cases := map[string][2]string{
		"everything":       {"airport ninja client", ""},
		"regions":          {"direct airport:日本 ninja:日本|俄罗斯", ""},
		"part of a region": {"airport:01|02 ninja", "airport:x4"},
		"manual region":    {"airport ninja direct", "airport:香港 ninja:俄罗斯"},
		"manual direct":    {"ninja", "direct client"},
		"only direct":      {"direct", ""},
	}
	for name, texts := range cases {
		test.Run(name, func(test *testing.T) {
			configured := Selection{Automatic: selectorsOf(test, texts[0]), Manual: selectorsOf(test, texts[1])}
			described := Describe(registered, sources, configured)
			if !described.IsValid() {
				test.Fatalf("invalid scope %+v", described)
			}
			before, after := describe(configured), describe(described.Selectors(sources, Selection{}, false))
			slices.Sort(before)
			slices.Sort(after)
			if !slices.Equal(before, after) {
				test.Errorf("the candidates changed from %q to %q, scope %+v", before, after, described)
			}
		})
	}
}

func TestNodesAndRegionsAreCombined(test *testing.T) {
	scope := Scope{Direct: DirectLast, Sources: map[string]SourceScope{
		"airport": {Others: UseNever, Regions: map[string]Use{"JP": UseAutomatic, "HK": UseManual}, Nodes: map[string]Use{"日本 03 x4": UseManual, "专线": UseAutomatic}},
		"client":  {Others: UseNever},
	}}
	// ninja 是保存之后才加进配置的
	configured := Selection{Automatic: selectorsOf(test, "ninja:日本 client")}
	expected := []string{"ninja/V1-日本 A", "airport/日本 01", "airport/日本 02", "airport/日本 03 x4*", "airport/香港 01*", "airport/专线", "direct"}
	if candidates := describe(scope.Selectors(sources, configured, false)); !slices.Equal(candidates, expected) {
		test.Errorf("unexpected candidates %q", candidates)
	}
}

func TestAddingASourceKeepsTheConfiguredOutlets(test *testing.T) {
	added := Scope{Sources: map[string]SourceScope{"client": {Others: UseAutomatic}}}
	cases := map[string][]string{
		"direct ninja:日本 airport:01": {"direct", "ninja/V1-日本 A", "airport/日本 01", "airport/香港 01", "client"},
		"ninja:日本 direct":            {"ninja/V1-日本 A", "client", "direct"},
		"ninja:日本":                   {"ninja/V1-日本 A", "client"},
	}
	for configured, expected := range cases {
		if candidates := describe(added.Selectors(sources, Selection{Automatic: selectorsOf(test, configured)}, false)); !slices.Equal(candidates, expected) {
			test.Errorf("%s: unexpected candidates %q", configured, candidates)
		}
	}
	manual := Selection{Automatic: selectorsOf(test, "ninja:日本"), Manual: selectorsOf(test, "direct")}
	if candidates := describe(added.Selectors(sources, manual, false)); !slices.Equal(candidates, []string{"ninja/V1-日本 A", "client", "direct*"}) {
		test.Errorf("unexpected candidates %q", candidates)
	}
}

func TestUnsupportedRegionsAreNeverUsedForClaude(test *testing.T) {
	everything := Scope{Direct: DirectFirst, Sources: map[string]SourceScope{
		"airport": {Others: UseAutomatic, Nodes: map[string]Use{"香港 01": UseManual}},
		"ninja":   {Others: UseAutomatic, Regions: map[string]Use{"RU": UseAutomatic}},
	}}
	expected := []string{"direct", "airport/日本 01", "airport/日本 02", "airport/日本 03 x4", "airport/专线", "ninja/V1-日本 A"}
	if candidates := describe(everything.Selectors(sources, Selection{}, true)); !slices.Equal(candidates, expected) {
		test.Errorf("unexpected candidates %q", candidates)
	}
}

func TestUnknownUsesAreRejected(test *testing.T) {
	invalid := map[string]Scope{
		"direct": {Direct: "sometimes"},
		"others": {Direct: DirectNever, Sources: map[string]SourceScope{"ninja": {}}},
		"region": {Direct: DirectNever, Sources: map[string]SourceScope{"ninja": {Others: UseNever, Regions: map[string]Use{"JP": "x"}}}},
		"node":   {Direct: DirectNever, Sources: map[string]SourceScope{"ninja": {Others: UseNever, Nodes: map[string]Use{"a": ""}}}},
	}
	for name, scope := range invalid {
		if scope.IsValid() {
			test.Errorf("%s: the scope was accepted", name)
		}
	}
}
