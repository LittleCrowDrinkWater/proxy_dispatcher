package app

import (
	"os"
	"path/filepath"
	"testing"

	"proxy_dispatcher/internal/settings"
)

func newStoreSettings() *settings.Settings {
	return &settings.Settings{
		ListenPort: 17900, WebPort: 17901, TrayIcon: true, ProbeSlots: 6, DirectDNS: []string{"223.5.5.5"}, Core: settings.CoreSettings{Path: "mihomo"},
		Services: []settings.ServiceSettings{{Name: "global", Match: []string{settings.DefaultMatch}, Outlets: []string{"direct"}, Policy: settings.PolicySticky}},
	}
}

func TestOnlyChangedPreferencesAreSaved(test *testing.T) {
	path := filepath.Join(test.TempDir(), "preferences.json")
	store := loadPreferences(path, newStoreSettings())
	values := store.effective.Preferences()
	values.ListenPort, values.TrayIcon, values.DirectDNS = 18000, false, []string{}
	if err := store.save(values); err != nil {
		test.Fatal(err)
	}

	edited := newStoreSettings()
	edited.WebPort = 18901
	effective := loadPreferences(path, edited).effective
	if effective.ListenPort != 18000 || effective.TrayIcon || len(effective.DirectDNS) != 0 {
		test.Errorf("the saved settings were not used: %+v", effective)
	}
	if effective.WebPort != 18901 {
		test.Errorf("settings that were never changed must follow the configuration, got web port %d", effective.WebPort)
	}

	if err := store.save(store.configured.Preferences()); err != nil {
		test.Fatal(err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "{}" {
		test.Errorf("nothing differs from the configuration, got %q, %v", content, err)
	}
}

func TestUnusableSavedPreferencesFallBackToTheConfiguration(test *testing.T) {
	for name, content := range map[string]string{"damaged": `{"listen_port":`, "wrong type": `{"direct_dns":7}`, "conflict after editing the configuration": `{"listen_port":17901}`} {
		test.Run(name, func(test *testing.T) {
			path := filepath.Join(test.TempDir(), "preferences.json")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				test.Fatal(err)
			}
			store := loadPreferences(path, newStoreSettings())
			if store.failure == nil || store.effective.ListenPort != 17900 || store.effective.DirectDNS[0] != "223.5.5.5" {
				test.Errorf("expected the configuration and a reason, got %+v, %v", store.effective, store.failure)
			}
		})
	}
}
