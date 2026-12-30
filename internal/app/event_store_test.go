package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"proxy_dispatcher/internal/status"
)

func TestSwitchRecordsAreRestored(test *testing.T) {
	path := filepath.Join(test.TempDir(), "events.json")
	store, events, err := loadEvents(path)
	if err != nil || len(events) != 0 {
		test.Fatalf("unexpected records %v, %v", events, err)
	}
	older := status.Event{At: time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC), Kind: status.EventRestored, Service: "global", To: "a"}
	newer := status.Event{At: older.At.Add(time.Minute), Kind: status.EventSwitched, Service: "global", From: "a", To: "b", Reason: "current_failed"}
	if err := store.save([]status.Event{newer, older}); err != nil {
		test.Fatal(err)
	}
	if _, events, err = loadEvents(path); err != nil || len(events) != 2 || events[0] != newer || events[1] != older {
		test.Errorf("unexpected records %+v, %v", events, err)
	}
	if err := os.Remove(path); err != nil {
		test.Fatal(err)
	}
	if err := store.save([]status.Event{newer, older}); err != nil {
		test.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		test.Error("the same records were written again")
	}
	if err := os.WriteFile(path, []byte(`[{"at":`), 0o600); err != nil {
		test.Fatal(err)
	}
	if _, events, err = loadEvents(path); err != nil || len(events) != 0 {
		test.Errorf("damaged records must be ignored: %v, %v", events, err)
	}
}
