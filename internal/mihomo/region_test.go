package mihomo

import (
	"net/netip"
	"os"
	"slices"
	"testing"

	"proxy_dispatcher/internal/mihomo/databasetest"
)

func TestRegionsIgnoreCompanyNames(test *testing.T) {
	dataDir := test.TempDir()
	addresses := []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("::ffff:1.0.0.1")}
	if _, err := IPDatabase.Regions(dataDir, addresses); err == nil {
		test.Error("a missing database must be reported")
	}
	if err := os.WriteFile(IPDatabase.path(dataDir), databasetest.IPDatabase(), 0o600); err != nil {
		test.Fatal(err)
	}
	regions, err := IPDatabase.Regions(dataDir, addresses)
	if err != nil || !slices.Equal(regions, []string{"US", "JP"}) {
		test.Errorf("unexpected regions %q, error %v", regions, err)
	}
	for _, found := range []any{nil, "", "cloudflare", []any{"google", "telegram"}, 7} {
		if region := regionCode(found); region != "" {
			test.Errorf("%v is not in %q", found, region)
		}
	}
}
