package npmlock_test

import (
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func TestManifestMismatchScopesAndEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, locked, current, version string
		production                     string
	}{
		{"changed-dev", `"devDependencies":{"a":"^1"}`, `"devDependencies":{"a":"^9"}`, "1.0.0", inventory.StatusComplete},
		{"removed-dev", `"devDependencies":{"a":"^1"}`, `"description":"no dependencies"`, "1.0.0", inventory.StatusComplete},
		{"added-dev", `"description":"no dependencies"`, `"devDependencies":{"a":"^9"}`, "", inventory.StatusComplete},
		{"changed-runtime", `"dependencies":{"a":"^1"}`, `"dependencies":{"a":"^9"}`, "1.0.0", inventory.StatusPartial},
		{"shadowed-dev", `"devDependencies":{"a":"^1"},"optionalDependencies":{"a":"^2"}`, `"devDependencies":{"a":"^9"},"optionalDependencies":{"a":"^2"}`, "2.0.0", inventory.StatusComplete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			packages := ""
			if tc.version != "" {
				packages = `,"node_modules/a":{"version":"` + tc.version + `"}`
			}
			files := lockFS(tc.locked, packages)
			files["package.json"] = &fstest.MapFile{Data: []byte(`{` + tc.current + `}`)}
			r := roundTrip(t, resolve(t, files))
			if r.Status != inventory.StatusPartial {
				t.Fatal("manifest drift not reported")
			}
			for _, issue := range r.AllDiagnostics() {
				if issue.Code != "npm_lock_manifest_mismatch" {
					continue
				}
				if !issue.AttributionComplete || len(issue.Occurrences) == 0 {
					t.Fatal("manifest gap lost declaration ownership")
				}
				for _, o := range issue.Occurrences {
					if o.DeclarationRef == "" {
						t.Fatal("manifest gap not bound to a declaration")
					}
				}
			}
			view, err := r.ForScope(inventory.Scope{ExcludeDev: true})
			if err != nil || view.Status != tc.production {
				t.Fatalf("err=%v status=%s want=%s", err, view.Status, tc.production)
			}
			if tc.production == inventory.StatusComplete {
				for _, d := range view.Document.Declarations {
					if d.DeclaredScope == "devDependencies" {
						t.Fatal("removed development syntax remains in view")
					}
				}
			}
			roundTrip(t, view)
		})
	}
}

func TestDirectAndUnknownCoverageGapsRemain(t *testing.T) {
	for _, tc := range []struct{ name, root, packages string }{
		{"root-range", `"dependencies":{"a":"^2"}`, `,"node_modules/a":{"version":"1.0.0"}`},
		{"root-identity", `"dependencies":{"a":"*"}`, `,"node_modules/a":{"version":"file:unknown"}`},
		{"direct-bundle", `"dependencies":{"a":"*"}`, `,"node_modules/a":{"version":"1.0.0","inBundle":true}`},
		{"orphan", `"description":"unknown installation path"`, `,"node_modules/a":{"version":"1.0.0"}`},
		{"bad-record", `"dependencies":{"a":"*"}`, `,"node_modules/a":null`},
		{"bad-link", `"dependencies":{"a":"*"}`, `,"node_modules/a":{"link":true,"resolved":"../../escape"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := resolve(t, lockFS(tc.root, tc.packages))
			for mask := range 8 {
				view, err := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
				if err != nil || view.Status != inventory.StatusPartial {
					t.Fatalf("coverage falsely cleared mask=%d status=%s err=%v", mask, view.Status, err)
				}
				roundTrip(t, view)
			}
		})
	}
}
