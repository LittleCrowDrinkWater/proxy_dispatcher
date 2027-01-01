package transfer

import (
	"errors"
	"testing"
	"time"

	"proxy_dispatcher/internal/settings"
)

func TestFileExpires(test *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	file, err := NewFile(24*time.Hour, now)
	if err != nil {
		test.Fatal(err)
	}
	for after, expected := range map[time.Duration]error{0: nil, 24*time.Hour - time.Second: nil, 24 * time.Hour: settings.ProblemTransferExpired} {
		if err := file.Check(now.Add(after)); !errors.Is(err, expected) {
			test.Errorf("after %s: expected %v, got %v", after, expected, err)
		}
	}
	file.Format = "proxy_dispatcher_configuration_2"
	if err := file.Check(now); !errors.Is(err, settings.ProblemTransferInvalid) {
		test.Errorf("a newer format must be refused, got %v", err)
	}
	for _, validity := range []time.Duration{0, -time.Hour, LongestValidity + time.Second} {
		if _, err := NewFile(validity, now); err == nil {
			test.Errorf("%s must be refused", validity)
		}
	}
}
