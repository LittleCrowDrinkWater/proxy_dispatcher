package browserpolicy

import "testing"

func TestOnlyCompleteSubcommandsAreAccepted(test *testing.T) {
	cases := map[string]struct {
		arguments []string
		expected  bool
	}{
		"on":            {[]string{Subcommand, "on"}, true},
		"missing state": {[]string{Subcommand}, false},
		"other":         {[]string{"run", "on"}, false},
		"nothing":       {nil, false},
	}
	for name, testCase := range cases {
		if IsSubcommand(testCase.arguments) != testCase.expected {
			test.Errorf("%s: expected %v", name, testCase.expected)
		}
	}
	if err := RunSubcommand([]string{Subcommand, "maybe"}); err == nil {
		test.Error("an unknown state must be refused")
	}
}
