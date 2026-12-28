package dependencycache

import (
	"net/http"
	"testing"
	"time"
)

func TestFreshClockToleranceAndTTL(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name          string
		offset        time.Duration
		status        int
		ttl           time.Duration
		refresh, want bool
	}{
		{"inside", 60*time.Second - time.Nanosecond, http.StatusOK, MutableTTL, false, true},
		{"boundary", 60 * time.Second, http.StatusOK, MutableTTL, false, true},
		{"outside", 60*time.Second + time.Nanosecond, http.StatusOK, MutableTTL, false, false},
		{"before expiry", -MutableTTL + time.Nanosecond, http.StatusOK, MutableTTL, false, true},
		{"expired", -MutableTTL, http.StatusOK, MutableTTL, false, false},
		{"release expired", -ReleaseTTL, http.StatusOK, ReleaseTTL, false, false},
		{"negative cached tolerated", 60 * time.Second, http.StatusNotFound, ReleaseTTL, false, true},
		{"negative release expired", -ReleaseNotFoundTTL, http.StatusNotFound, ReleaseTTL, false, false},
		{"negative mutable expired", -MutableNotFoundTTL, http.StatusNotFound, MutableTTL, false, false},
		{"refresh overrides tolerance", 30 * time.Second, http.StatusOK, ReleaseTTL, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := New(nil, Config{Refresh: tc.refresh})
			client.now = func() time.Time { return now }
			stored := now.Add(tc.offset)
			e := &entry{Stored: stored, Status: tc.status}
			if got := client.fresh(e, tc.ttl); got != tc.want || !e.Stored.Equal(stored) {
				t.Fatalf("fresh=%t want=%t stored=%s", got, tc.want, e.Stored)
			}
		})
	}
}
