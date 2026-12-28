package versionaudit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDirectoryClockTolerance(t *testing.T) {
	for _, offline := range []bool{false, true} {
		for _, tc := range []struct {
			name   string
			offset time.Duration
			want   bool
		}{
			{"small future", 30 * time.Second, true},
			{"large future", time.Hour, false},
			{"fresh", -time.Minute, true},
			{"stale", -48 * time.Hour, offline},
		} {
			t.Run(tc.name+map[bool]string{true: " offline", false: " online"}[offline], func(t *testing.T) {
				d := CachedDirectory{CacheDir: t.TempDir(), Offline: offline}
				path := filepath.Join(d.CacheDir, "fixture.json")
				data, err := json.Marshal(cacheRecord{Fetched: time.Now().Add(tc.offset), Versions: []string{"1.0"}})
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				versions, hit := d.cached(path)
				if hit != tc.want || hit && (len(versions) != 1 || versions[0] != "1.0") {
					t.Fatalf("versions=%v hit=%t", versions, hit)
				}
				after, err := os.ReadFile(path)
				if err != nil || string(after) != string(data) {
					t.Fatal("read changed timestamp", err)
				}
			})
		}
	}
}
