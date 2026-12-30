package probe

import (
	"slices"
	"testing"
)

var testSites = []string{"youtube", "x", "google"}

func TestJudge(test *testing.T) {
	const directExit, proxyExit = "203.0.113.1", "198.51.100.7"
	// 公司网络：直连能打开 google，打不开另外两个
	company := Control{Observation: Observation{Opened: []string{"google"}, ExitAddress: directExit}, Trusted: true}
	brokenDirect := Control{Trusted: true}
	throughTun := Control{Observation: Observation{Opened: testSites, ExitAddress: proxyExit}}
	cases := map[string]struct {
		opened   []string
		exit     string
		control  Control
		expected Verdict
	}{
		"opens a blocked site":               {[]string{"youtube"}, "", company, VerdictHealthy},
		"blocked site proves even same exit": {[]string{"youtube", "google"}, directExit, company, VerdictHealthy},
		"only open site, other exit":         {[]string{"google"}, proxyExit, company, VerdictHealthy},
		"only open site, same exit":          {[]string{"google"}, directExit, company, VerdictNotProxied},
		"only open site, unknown exit":       {[]string{"google"}, "", company, VerdictNotProxied},
		"exit only":                          {nil, proxyExit, company, VerdictDegraded},
		"nothing works":                      {nil, "", company, VerdictUnreachable},
		"no usable control, opens some":      {[]string{"google"}, proxyExit, brokenDirect, VerdictDegraded},
		"no usable control, opens all":       {testSites, proxyExit, brokenDirect, VerdictHealthy},
		"untrusted control, same exit":       {testSites, proxyExit, throughTun, VerdictHealthy},
		"untrusted control, opens some":      {[]string{"google"}, directExit, throughTun, VerdictDegraded},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			observation := Observation{Opened: testCase.opened, ExitAddress: testCase.exit, Complete: true}
			if verdict := Judge(observation, testCase.control, testSites); verdict != testCase.expected {
				test.Fatalf("expected %s, got %s", testCase.expected, verdict)
			}
		})
	}
}

func TestControlHistoryRemembersSitesThatOpenOccasionally(test *testing.T) {
	var history ControlHistory
	if len(history.Current().ProofSites(testSites)) != 0 {
		test.Fatal("an empty history must not prove anything")
	}
	history.Add(Observation{Opened: []string{"google", "youtube"}, ExitAddress: "203.0.113.1", Complete: true}, true)
	history.Add(Observation{ExitAddress: "203.0.113.1", Complete: true}, true)
	if sites := history.Current().ProofSites(testSites); !slices.Equal(sites, []string{"x"}) {
		test.Errorf("a site opened directly a moment ago must not count as proof, got %q", sites)
	}
	for range controlHistorySize {
		history.Add(Observation{Opened: []string{"google"}, ExitAddress: "203.0.113.1", Complete: true}, true)
	}
	if sites := history.Current().ProofSites(testSites); !slices.Contains(sites, "youtube") || slices.Contains(sites, "google") {
		test.Errorf("old results must expire, got %q", sites)
	}
	history.Add(Observation{Opened: []string{"x"}, ExitAddress: "192.0.2.5", Complete: true}, true)
	if current := history.Current(); current.HasOpened("google") || current.ExitAddress != "192.0.2.5" {
		test.Errorf("results from another network must be dropped: %+v", current)
	}
}
