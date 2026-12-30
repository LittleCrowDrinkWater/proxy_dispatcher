package routing

import (
	"errors"
	"slices"
	"strconv"
	"testing"
)

func linesOf(rules []Rule) map[string][]string {
	lines := make(map[string][]string)
	for _, set := range NewRuleSets([]Service{{Name: "company"}, {Name: "global"}}) {
		if content := set.Lines(rules); len(content) > 0 {
			lines[set.Name] = content
		}
	}
	return lines
}

func TestNarrowerRulesWin(test *testing.T) {
	company := func(kind Kind, value string) Rule { return Rule{kind, value, ActionService, "company"} }
	direct := func(kind Kind, value string) Rule { return Rule{kind, value, ActionDirect, ""} }
	cases := map[string]struct {
		rules    []Rule
		expected map[string][]string
	}{
		"unrelated": {
			[]Rule{company(KindSite, "a.com"), direct(KindSite, "ba.com")},
			map[string][]string{"page_site_service_company": {"DOMAIN-SUFFIX,a.com"}, "page_site_direct": {"DOMAIN-SUFFIX,ba.com"}},
		},
		"same target": {
			[]Rule{direct(KindSite, "a.com"), direct(KindSite, "b.a.com")},
			map[string][]string{"page_site_direct": {"DOMAIN-SUFFIX,a.com", "DOMAIN-SUFFIX,b.a.com"}},
		},
		"nested": {
			[]Rule{direct(KindSite, "a.com"), company(KindSite, "b.a.com"), direct(KindSite, "c.b.a.com")},
			map[string][]string{
				"page_site_direct":          {"AND,((DOMAIN-SUFFIX,a.com),(NOT,((DOMAIN-SUFFIX,b.a.com))))", "DOMAIN-SUFFIX,c.b.a.com"},
				"page_site_service_company": {"AND,((DOMAIN-SUFFIX,b.a.com),(NOT,((DOMAIN-SUFFIX,c.b.a.com))))"},
			},
		},
		"networks": {
			[]Rule{direct(KindNetwork, "8.0.0.0/8"), company(KindNetwork, "8.8.0.0/16"), company(KindNetwork, "9.0.0.0/8")},
			map[string][]string{
				"page_network_direct":          {"AND,((IP-CIDR,8.0.0.0/8),(NOT,((IP-CIDR,8.8.0.0/16))))"},
				"page_network_service_company": {"IP-CIDR,8.8.0.0/16", "IP-CIDR,9.0.0.0/8"},
			},
		},
		"different kinds": {
			[]Rule{direct(KindProgram, "a.exe"), company(KindSite, "a.com"), {KindProgram, "b.exe", ActionBlock, ""}},
			map[string][]string{"page_program_direct": {"PROCESS-NAME,a.exe"}, "page_site_service_company": {"DOMAIN-SUFFIX,a.com"}, "page_program_block": {"PROCESS-NAME,b.exe"}},
		},
	}
	for name, testCase := range cases {
		lines := linesOf(testCase.rules)
		if len(lines) != len(testCase.expected) {
			test.Errorf("%s: unexpected files %v", name, lines)
		}
		for file, expected := range testCase.expected {
			if !slices.Equal(lines[file], expected) {
				test.Errorf("%s: %s holds %q", name, file, lines[file])
			}
		}
	}
}

func TestPutReplacesTheRuleForTheSameTraffic(test *testing.T) {
	rules, _ := Put(nil, Rule{KindProgram, "Game.exe", ActionDirect, ""})
	rules, _ = Put(rules, Rule{KindProgram, "game.exe", ActionBlock, ""})
	rules, _ = Put(rules, Rule{KindSite, "game.exe", ActionDirect, ""})
	if len(rules) != 2 || rules[0].Action != ActionBlock {
		test.Errorf("unexpected rules %+v", rules)
	}
	if rules = Remove(rules, KindProgram, "GAME.exe"); len(rules) != 1 || rules[0].Kind != KindSite {
		test.Errorf("unexpected rules after removing one: %+v", rules)
	}
	for i := range ruleLimit - 1 {
		rules, _ = Put(rules, Rule{KindSite, strconv.Itoa(i) + ".com", ActionDirect, ""})
	}
	if _, err := Put(rules, Rule{KindSite, "one.more.com", ActionDirect, ""}); !errors.Is(err, ProblemTooMany) || len(rules) != ruleLimit {
		test.Errorf("%d rules, %v", len(rules), err)
	}
	if _, err := Put(rules, Rule{KindSite, "1.com", ActionBlock, ""}); err != nil {
		test.Errorf("a rule could not be changed at the limit: %v", err)
	}
}

func TestRetargetFollowsARenamedService(test *testing.T) {
	rules := []Rule{{KindSite, "a.com", ActionService, "video"}, {KindSite, "b.com", ActionService, "other"}, {KindSite, "c.com", ActionDirect, ""}}
	updated := Retarget(rules, "video", "films")
	if updated[0].Service != "films" || updated[1] != rules[1] || updated[2] != rules[2] || rules[0].Service != "video" {
		test.Errorf("unexpected rules %+v from %+v", updated, rules)
	}
}
