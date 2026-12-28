package cachetime

import (
	"testing"
	"time"
)

func TestAge(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		stored time.Time
		valid  bool
	}{
		{"zero", time.Time{}, false},
		{"now", now, true},
		{"past", now.Add(-31 * 24 * time.Hour), true},
		{"inside", now.Add(FutureTolerance - time.Nanosecond), true},
		{"boundary", now.Add(FutureTolerance), true},
		{"outside", now.Add(FutureTolerance + time.Nanosecond), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			age, valid := Age(tc.stored, now)
			if valid != tc.valid || age != now.Sub(tc.stored) {
				t.Fatalf("age=%s valid=%t", age, valid)
			}
		})
	}
}
