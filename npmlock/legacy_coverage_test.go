package npmlock_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

func TestLegacyCoverageFollowsRetainedOccurrences(t *testing.T) {
	r := roundTrip(t, resolveLegacyFixture(t))
	before, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for mask := range 8 {
		view, err := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
		if err != nil {
			t.Fatal(err)
		}
		view = roundTrip(t, view)
		expected, observed := map[string]bool{}, map[string]bool{}
		for _, n := range view.Document.Nodes {
			if !n.Project {
				expected[n.ID] = true
			}
		}
		for _, d := range view.AllDiagnostics() {
			if d.Code != "npm_lock_v1_metadata_unverified" {
				continue
			}
			for _, o := range d.Occurrences {
				observed[o.NodeRef] = true
			}
		}
		if !reflect.DeepEqual(expected, observed) {
			t.Fatalf("mask=%d metadata gaps escaped their installation occurrences", mask)
		}
		if mask&1 != 0 && len(named(view, "tool")) != 0 {
			t.Fatal("development installation retained")
		}
		if len(expected) > 0 && view.Status != inventory.StatusPartial {
			t.Fatal("metadata uncertainty hidden")
		}
	}
	after, err := json.Marshal(r)
	if err != nil || string(before) != string(after) {
		t.Fatal("projection mutated full coverage", err)
	}
}

func resolveLegacyFixture(t *testing.T) inventory.Result {
	t.Helper()
	r, err := npmlock.Resolve(context.Background(), projectFixture(t, "legacy", 3), npmlock.Options{Path: "package-lock-v1.json"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLegacyKnownEmptyAndUnknownRootCoverage(t *testing.T) {
	for _, tc := range []struct{ name, manifest, status string }{
		{"known-empty", `{"name":"app","version":"1.0.0"}`, inventory.StatusComplete},
		{"known-optional-absent", `{"name":"app","version":"1.0.0","optionalDependencies":{"absent":"*"}}`, inventory.StatusComplete},
		{"unknown-root", "", inventory.StatusPartial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{"package-lock.json": {Data: []byte(`{"name":"app","version":"1.0.0","lockfileVersion":1,"dependencies":{}}`)}}
			if tc.manifest != "" {
				files["package.json"] = &fstest.MapFile{Data: []byte(tc.manifest)}
			}
			r := roundTrip(t, resolve(t, files))
			if r.Status != tc.status {
				t.Fatalf("status=%s want=%s diagnostics=%+v", r.Status, tc.status, r.AllDiagnostics())
			}
			for mask := range 8 {
				view, err := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
				if err != nil || view.Status != tc.status {
					t.Fatal("root coverage changed without evidence", err, view.Status)
				}
				roundTrip(t, view)
			}
		})
	}
}
