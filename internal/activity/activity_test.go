package activity

import (
	"errors"
	"log/slog"
	"strings"
	"testing"

	"proxy_dispatcher/internal/status"
)

func TestTrafficHistoryKeepsTheLatestSamples(test *testing.T) {
	var history TrafficHistory
	if samples := history.Traffic().Samples; samples == nil {
		test.Error("the page expects a list even before the first sample")
	}
	for i := range int64(sampleLimit + 5) {
		history.Add(status.TrafficSample{Download: i}, i, i*2)
	}
	traffic := history.Traffic()
	if len(traffic.Samples) != sampleLimit || traffic.Samples[0].Download != 5 || traffic.DownloadTotal != (sampleLimit+4)*2 {
		test.Fatalf("unexpected history of %d samples: %+v", len(traffic.Samples), traffic.Samples[0])
	}
	traffic.Samples[0].Download = -1
	if history.Traffic().Samples[0].Download != 5 {
		test.Error("a reader can modify the history")
	}
}

func TestLogHistoryReturnsOnlyNewEntries(test *testing.T) {
	history := NewLogHistory()
	for range entryLimit + 10 {
		history.Add(status.LogFromCore, status.LogInfo, "line")
	}
	cases := map[string]struct {
		after    int64
		expected int
		first    int64
	}{
		"everything":             {0, entryLimit, 11},
		"dropped entries":        {5, entryLimit, 11},
		"new entries":            {entryLimit + 7, 3, entryLimit + 8},
		"up to date":             {entryLimit + 10, 0, 0},
		"from the previous run":  {entryLimit + 999, entryLimit, 11},
		"last entry of the list": {entryLimit + 9, 1, entryLimit + 10},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			entries := history.After(testCase.after)
			if len(entries) != testCase.expected || entries == nil {
				test.Fatalf("expected %d entries, got %d", testCase.expected, len(entries))
			}
			if len(entries) > 0 && entries[0].Sequence != testCase.first {
				test.Errorf("expected to start with %d, got %d", testCase.first, entries[0].Sequence)
			}
		})
	}
}

func TestCredentialsInAddressesAreHidden(test *testing.T) {
	cases := map[string]string{
		`Get "https://sub.example.com/link/abcdef?token=1": timeout`: `Get "https://sub.example.com/…": timeout`,
		"https://user:password@sub.example.com/link failed":          "https://sub.example.com/… failed",
		"https://sub.example.com?token=1":                            "https://sub.example.com/…",
		"status page address=http://127.0.0.1:17901":                 "status page address=http://127.0.0.1:17901",
		"[TCP] 127.0.0.1:1 --> x.com:443 match Match using a/b[c]":   "[TCP] 127.0.0.1:1 --> x.com:443 match Match using a/b[c]",
	}
	for text, expected := range cases {
		history := NewLogHistory()
		history.Add(status.LogFromCore, status.LogWarning, text)
		if actual := history.After(0)[0].Text; actual != expected {
			test.Errorf("expected %q, got %q", expected, actual)
		}
	}
}

func TestDispatcherLogsAreRecorded(test *testing.T) {
	history := NewLogHistory()
	logger := slog.New(NewLogHandler(history))
	logger.Debug("not recorded")
	logger.With("service", "global").Warn("switched outlet", "to", "airport/日本 01", "from", "", "error", errors.New("timeout"))
	logger.Error("failed")
	entries := history.After(0)
	if len(entries) != 2 || entries[0].Level != status.LogWarning || entries[1].Level != status.LogError || entries[0].Origin != status.LogFromDispatcher {
		test.Fatalf("unexpected entries: %+v", entries)
	}
	if expected := `switched outlet service=global to="airport/日本 01" from="" error=timeout`; entries[0].Text != expected {
		test.Errorf("expected %q, got %q", expected, entries[0].Text)
	}
	if strings.Contains(entries[1].Text, "service") {
		test.Error("attributes leaked into another logger")
	}
}
