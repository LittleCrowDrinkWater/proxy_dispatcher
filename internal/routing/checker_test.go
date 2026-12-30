package routing

import (
	"errors"
	"runtime"
	"testing"
)

func newTestChecker() Checker {
	return Checker{
		Services:         []Service{{Name: "claude", CanCarryClaude: true}, {Name: "company"}, {Name: "global", CanCarryClaude: true}},
		BypassedPrograms: []string{"ninja.exe"},
	}
}

func TestCheckNormalizesValues(test *testing.T) {
	program := "chrome"
	if runtime.GOOS == "windows" {
		program = "chrome.exe"
	}
	cases := []struct {
		kind            Kind
		value, expected string
	}{
		{KindSite, " Example.COM ", "example.com"},
		{KindSite, "https://www.example.com:8443/path?q=1#x", "www.example.com"},
		{KindSite, "example.com/path", "example.com"},
		{KindSite, "*.example.com", "example.com"},
		{KindSite, "+.example.com.", "example.com"},
		{KindSite, "a_b.xn--fiqs8s.cn", "a_b.xn--fiqs8s.cn"},
		{KindNetwork, "8.8.8.8", "8.8.8.8/32"},
		{KindNetwork, "8.8.8.8/16", "8.8.0.0/16"},
		{KindNetwork, "::ffff:8.8.8.8", "8.8.8.8/32"},
		{KindNetwork, "2001:db8::1/32", "2001:db8::/32"},
		{KindProgram, `"C:\Program Files\Some App\Some App.exe"`, "Some App.exe"},
		{KindProgram, "微信.exe", "微信.exe"},
		{KindProgram, "chrome", program},
	}
	for _, testCase := range cases {
		checked, err := newTestChecker().Check(Rule{Kind: testCase.kind, Value: testCase.value, Action: ActionBlock, Service: "ignored"})
		if err != nil || checked.Value != testCase.expected || checked.Service != "" {
			test.Errorf("%q became %+v, %v", testCase.value, checked, err)
		}
	}
}

func TestCheckExplainsWhyARuleCannotBeUsed(test *testing.T) {
	cases := []struct {
		rule     Rule
		expected Problem
	}{
		{Rule{KindSite, "", ActionDirect, ""}, ProblemSiteInvalid},
		{Rule{KindSite, "com", ActionDirect, ""}, ProblemSiteInvalid},
		{Rule{KindSite, "bad site.com", ActionDirect, ""}, ProblemSiteInvalid},
		{Rule{KindSite, "a.com,DIRECT", ActionDirect, ""}, ProblemSiteInvalid},
		{Rule{KindSite, "a.com)),(MATCH", ActionDirect, ""}, ProblemSiteInvalid},
		{Rule{KindSite, "例子.中国", ActionDirect, ""}, ProblemSiteInvalid},
		{Rule{KindSite, "http://8.8.8.8/", ActionDirect, ""}, ProblemSiteIsAddress},
		{Rule{KindNetwork, "example.com", ActionDirect, ""}, ProblemNetworkInvalid},
		{Rule{KindNetwork, "fe80::1%eth0", ActionDirect, ""}, ProblemNetworkInvalid},
		{Rule{KindNetwork, "0.0.0.0/0", ActionDirect, ""}, ProblemNetworkTooBroad},
		{Rule{KindNetwork, "2000::/3", ActionDirect, ""}, ProblemNetworkTooBroad},
		{Rule{KindNetwork, "192.168.1.0/24", ActionBlock, ""}, ProblemNetworkLocal},
		{Rule{KindProgram, `C:\Tools\`, ActionDirect, ""}, ProblemProgramInvalid},
		{Rule{KindProgram, "a.exe,DIRECT", ActionDirect, ""}, ProblemProgramInvalid},
		{Rule{KindProgram, "Ninja.exe", ActionBlock, ""}, ProblemProgramBypassed},
		{Rule{"other", "a.com", ActionDirect, ""}, ProblemKindUnknown},
		{Rule{KindSite, "a.com", "other", ""}, ProblemTargetUnknown},
		{Rule{KindSite, "a.com", ActionService, "missing"}, ProblemTargetUnknown},
		{Rule{KindSite, "claude.ai", ActionDirect, ""}, ProblemRegionUnchecked},
		{Rule{KindSite, "api.anthropic.com", ActionService, "company"}, ProblemRegionUnchecked},
	}
	for _, testCase := range cases {
		_, err := newTestChecker().Check(testCase.rule)
		problem, isProblem := errors.AsType[Problem](err)
		if !isProblem || problem != testCase.expected {
			test.Errorf("%+v gave %v instead of %s", testCase.rule, err, testCase.expected)
		}
	}
	for _, target := range []Rule{{Action: ActionService, Service: "global"}, {Action: ActionService, Service: "claude"}, {Action: ActionBlock}} {
		target.Kind, target.Value = KindSite, "claude.ai"
		if _, err := newTestChecker().Check(target); err != nil {
			test.Errorf("%+v was refused: %v", target, err)
		}
	}
}
