package npmlock_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

func lockVersion(t *testing.T, files fstest.MapFS, version int) fstest.MapFS {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(files["package-lock.json"].Data, &value); err != nil {
		t.Fatal(err)
	}
	value["lockfileVersion"] = version
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	files["package-lock.json"] = &fstest.MapFile{Data: data}
	return files
}

func roundTrip(t *testing.T, r inventory.Result) inventory.Result {
	t.Helper()
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var read inventory.Result
	if err = json.Unmarshal(data, &read); err != nil {
		t.Fatal(err)
	}
	if err = read.Validate(); err != nil {
		t.Fatal(err)
	}
	return read
}

func TestRelationLimitRetainsLockFactsAndDeclarations(t *testing.T) {
	for _, version := range []int{2, 3} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			files := lockVersion(t, lockFS(`"dependencies":{"a":"*","b":"*","c":"*"}`,
				`,"node_modules/a":{"version":"1.0.0","dependencies":{"leaf":"^2"}},"node_modules/b":{"version":"1.0.0"},"node_modules/c":{"version":"1.0.0"},"node_modules/leaf":{"version":"2.0.0"}`), version)
			r, err := npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock.json", MaxRelations: 1})
			if !errors.Is(err, npmlock.ErrLimit) || r.Status != inventory.StatusPartial {
				t.Fatalf("status=%s err=%v", r.Status, err)
			}
			r = roundTrip(t, r)
			if len(r.Document.Relations) != 1 || len(inventory.ForMatching(r.Document).Components) != 4 {
				t.Fatalf("lost identities or fabricated edges: %+v", r.Document)
			}
			declarations := len(r.Document.Declarations)
			for _, c := range r.Document.Components {
				declarations += len(c.Declarations)
			}
			if declarations != 4 || len(r.Document.Declarations) != 3 {
				t.Fatalf("lost declarations: %d", declarations)
			}
			for _, d := range r.Document.Declarations {
				if d.Disposition != inventory.DeclarationNotPropagated || d.Reason == "" || d.NodeID == "" || d.SubjectPURL == "" {
					t.Fatalf("unresolved declaration lost ownership: %+v", d)
				}
			}
			for _, n := range r.Document.Nodes {
				if !n.Project && n.Context["npm_install_path"] != "node_modules/a" && n.Directness != inventory.DirectnessUnknown {
					t.Fatalf("invented path: %+v", n)
				}
			}
			for mask := range 8 {
				view, err := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
				if err != nil || view.Status != inventory.StatusPartial || len(inventory.ForMatching(view.Document).Components) != 4 {
					t.Fatalf("limit concealed/unknown facts dropped: %v %+v", err, view)
				}
				roundTrip(t, view)
			}
			full := resolve(t, files)
			if full.Status != inventory.StatusComplete || len(full.Document.Relations) != 4 || len(full.Document.Declarations) != 0 {
				t.Fatalf("normal graph changed: %+v", full)
			}
		})
	}
}

func TestMissingDeclarationScopeProjection(t *testing.T) {
	for _, version := range []int{2, 3} {
		for _, tc := range []struct {
			name, root, packages string
			direct, production   string
		}{
			{"root", `"dependencies":{"missing":"*"}`, "", inventory.StatusPartial, inventory.StatusPartial},
			{"direct-owner", `"dependencies":{"a":"*"}`, `,"node_modules/a":{"version":"1.0.0","dependencies":{"missing":"*"}}`, inventory.StatusComplete, inventory.StatusPartial},
			{"transitive-owner", `"dependencies":{"a":"*"}`, `,"node_modules/a":{"version":"1.0.0","dependencies":{"b":"*"}},"node_modules/b":{"version":"1.0.0","dependencies":{"missing":"*"}}`, inventory.StatusComplete, inventory.StatusPartial},
			{"development", `"devDependencies":{"missing":"*"}`, "", inventory.StatusPartial, inventory.StatusComplete},
			{"peer", `"dependencies":{"a":"*"}`, `,"node_modules/a":{"version":"1.0.0","peerDependencies":{"missing":"*"}}`, inventory.StatusComplete, inventory.StatusPartial},
			{"shared", `"dependencies":{"a":"*"},"devDependencies":{"b":"*"}`, `,"node_modules/a":{"version":"1.0.0","dependencies":{"shared":"*"}},"node_modules/b":{"version":"1.0.0","dependencies":{"shared":"*"}},"node_modules/shared":{"version":"1.0.0","dependencies":{"missing":"*"}}`, inventory.StatusComplete, inventory.StatusPartial},
		} {
			t.Run(fmt.Sprintf("%d/%s", version, tc.name), func(t *testing.T) {
				r := roundTrip(t, resolve(t, lockVersion(t, lockFS(tc.root, tc.packages), version)))
				before, _ := json.Marshal(r)
				for mask := range 8 {
					want := inventory.StatusPartial
					if mask&1 != 0 {
						want = tc.production
					}
					if mask&2 != 0 && tc.direct == inventory.StatusComplete {
						want = inventory.StatusComplete
					}
					view, err := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
					if err != nil || view.Status != want {
						t.Fatalf("mask=%d want=%s err=%v result=%+v", mask, want, err, view)
					}
					if want == inventory.StatusComplete && (len(view.AllDiagnostics()) != 0 || len(view.Document.Declarations) != 0) {
						t.Fatal("removed dependency still owns declarations/diagnostics")
					}
					roundTrip(t, view)
				}
				after, _ := json.Marshal(r)
				if string(before) != string(after) {
					t.Fatal("projection mutated full result")
				}
			})
		}
	}
}
