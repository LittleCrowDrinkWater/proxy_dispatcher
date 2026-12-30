package version

import (
	"runtime/debug"
	"testing"
)

func TestVersionNamesReleasesAndCommits(test *testing.T) {
	revision := []debug.BuildSetting{{Key: "GOOS", Value: "windows"}, {Key: "vcs.revision", Value: "fedcba9876543210"}}
	cases := map[string]struct {
		version  string
		settings []debug.BuildSetting
		expected string
	}{
		"release":           {"v1.2.0", revision, "v1.2.0"},
		"changed release":   {"v1.2.0+dirty", revision, "dev-fedcba9"},
		"between releases":  {"v1.2.1-0.20261230090000-fedcba987654", revision, "dev-fedcba9"},
		"without a history": {"(devel)", nil, "dev"},
	}
	for name, testCase := range cases {
		information := &debug.BuildInfo{Main: debug.Module{Version: testCase.version}, Settings: testCase.settings}
		if described := describe(information); described != testCase.expected {
			test.Errorf("%s: expected %q, got %q", name, testCase.expected, described)
		}
	}
}
