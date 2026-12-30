package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSavedSourceOrderFollowsTheConfiguration(test *testing.T) {
	cases := map[string]struct {
		content  string
		expected []string
	}{
		"saved":          {`["ninja","airport","links"]`, []string{"ninja", "airport", "links"}},
		"new source":     {`["links","ninja"]`, []string{"links", "ninja", "airport"}},
		"removed source": {`["old","ninja","airport","links"]`, []string{"ninja", "airport", "links"}},
		"repeated":       {`["ninja","ninja"]`, []string{"ninja", "airport", "links"}},
		"reset":          {`[]`, nil},
		"all removed":    {`["old"]`, nil},
		"damaged":        {`{`, nil},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			path := filepath.Join(test.TempDir(), "source_order.json")
			if err := os.WriteFile(path, []byte(testCase.content), 0o600); err != nil {
				test.Fatal(err)
			}
			store, err := loadSourceOrder(path, []string{"airport", "ninja", "links"})
			if err != nil || !slices.Equal(store.order, testCase.expected) {
				test.Errorf("expected %q, got %q, error %v", testCase.expected, store.order, err)
			}
		})
	}
}

func TestSourceOrderMustNameEverySource(test *testing.T) {
	store := &sourceOrderStore{configured: []string{"airport", "ninja"}}
	for expected, orders := range map[bool][][]string{
		true:  {nil, {"ninja", "airport"}},
		false: {{"ninja"}, {"ninja", "ninja"}, {"ninja", "old"}, {"ninja", "airport", "old"}},
	} {
		for _, order := range orders {
			if store.accepts(order) != expected {
				test.Errorf("%q: expected %v", order, expected)
			}
		}
	}
}
