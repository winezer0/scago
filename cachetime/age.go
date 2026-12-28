// Package cachetime defines the clock-skew boundary for persistent metadata.
// Resource owners retain responsibility for TTLs and offline stale reuse.
package cachetime

import "time"

// FutureTolerance permits small wall-clock corrections after a cache write.
const FutureTolerance = 60 * time.Second

// Age returns the unmodified age and whether stored is a nonzero timestamp no
// more than FutureTolerance ahead of now. Callers must enforce their own TTL.
// Reads never rewrite stored, so tolerance cannot renew an entry's lifetime.
func Age(stored, now time.Time) (time.Duration, bool) {
	age := now.Sub(stored)
	return age, !stored.IsZero() && age >= -FutureTolerance
}
