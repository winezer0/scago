package npmlock_test

import (
	"fmt"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func projectFixture(t *testing.T, name string, version int) fstest.MapFS {
	t.Helper()
	sources := os.DirFS("../testdata/npm_projects/" + name)
	files := fstest.MapFS{}
	if err := fs.WalkDir(sources, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(sources, name)
		if err == nil {
			files[name] = &fstest.MapFile{Data: data}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return lockVersion(t, files, version)
}

func TestManifestComparisonIncludesShadowedDeclarations(t *testing.T) {
	for _, version := range []int{2, 3} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			r := resolve(t, projectFixture(t, "shadowed-manifest", version))
			if r.Status != inventory.StatusPartial {
				t.Fatal("shadowed manifest drift was not reported")
			}
			found := false
			for _, d := range r.Document.Declarations {
				found = found || d.Version == "^9"
			}
			if !found {
				t.Fatal("original manifest declaration lost")
			}
			if len(named(r, "a")) != 1 || named(r, "a")[0].Version != "2.0.0" {
				t.Fatal("manifest changed selected lock identity")
			}
			roundTrip(t, r)
		})
	}
}

func TestSharedDirectTargetDoesNotRetainTransitiveRangeGap(t *testing.T) {
	for _, version := range []int{2, 3} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			r := resolve(t, projectFixture(t, "direct-range", version))
			if r.Status != inventory.StatusPartial {
				t.Fatal("unverified transitive requirement missing")
			}
			view, err := r.ForScope(inventory.Scope{DirectOnly: true})
			if err != nil || view.Status != inventory.StatusComplete {
				t.Fatalf("err=%v direct=%s diagnostics=%v", err, view.Status, view.AllDiagnostics())
			}
			if len(view.Document.Components) != 2 {
				t.Fatal("direct shared target lost")
			}
			for _, c := range view.Document.Components {
				for _, d := range c.Declarations {
					if d.Version == "^2" {
						t.Fatal("transitive declaration retained")
					}
				}
			}
			roundTrip(t, view)
		})
	}
}

func TestIdentityAndUnsupportedDiagnosticsFollowOccurrences(t *testing.T) {
	for _, extra := range []string{`"version":"file:unknown"`, `"version":"1.0.0","inBundle":true`} {
		r := resolve(t, lockFS(`"dependencies":{"a":"^1"}`, `,"node_modules/a":{"version":"1.0.0","dependencies":{"b":"^1"}},"node_modules/b":{`+extra+`}`))
		if r.Status != inventory.StatusPartial {
			t.Fatal("coverage gap absent")
		}
		view, err := r.ForScope(inventory.Scope{DirectOnly: true})
		if err != nil || view.Status != inventory.StatusComplete || len(named(view, "b")) != 0 {
			t.Fatalf("err=%v direct=%s diagnostics=%v", err, view.Status, view.AllDiagnostics())
		}
	}
}
