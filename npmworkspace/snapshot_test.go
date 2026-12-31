package npmworkspace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

// Reuse the lock parser's cross-file fixture. No copied lock graph is maintained
// here: discovery must preserve the authoritative parser's identities and paths.
func TestRepositoryFixture(t *testing.T) {
	verifyLockedSnapshot(t, filepath.Join("..", "testdata", "npm_projects", "lock-graph"))
}

func TestExternalSourceSnapshot(t *testing.T) {
	root := os.Getenv("SCAGO_NPM_PROJECT_ROOT")
	if root == "" {
		t.Skip("SCAGO_NPM_PROJECT_ROOT not configured")
	}
	verifyLockedSnapshot(t, root)
}

func verifyLockedSnapshot(t *testing.T, root string) {
	t.Helper()
	confined, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer confined.Close()
	lock := os.Getenv("SCAGO_NPM_PROJECT_LOCK")
	if lock == "" {
		lock = lockName
	}
	baseline, err := npmlock.Resolve(context.Background(), confined.FS(), npmlock.Options{Path: lock})
	if err != nil {
		t.Fatal(err)
	}
	r, err := verified(t, confined.FS(), Options{Root: "."})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, project := range r.Document.Analysis.Projects {
		if project.Entry == lock {
			found = true
			if project.Status != baseline.Status {
				t.Fatalf("entry status=%s baseline=%s", project.Status, baseline.Status)
			}
		}
	}
	if !found {
		t.Fatal("root lock was not discovered")
	}
	// This fixture and the explicit v1/v3 acceptance repositories contain one
	// independent project. Workspace manifests are part of that lock result.
	if len(r.Document.Analysis.Projects) != 1 {
		t.Fatalf("unexpected independent projects: %+v", r.Document.Analysis.Projects)
	}
	if len(r.Document.Nodes) != len(baseline.Document.Nodes) || len(r.Document.Relations) != len(baseline.Document.Relations) || len(r.Document.Declarations) != len(baseline.Document.Declarations) {
		t.Fatalf("changed graph: nodes=%d/%d relations=%d/%d declarations=%d/%d", len(r.Document.Nodes), len(baseline.Document.Nodes), len(r.Document.Relations), len(baseline.Document.Relations), len(r.Document.Declarations), len(baseline.Document.Declarations))
	}
	for mask := 0; mask < 8; mask++ {
		scope := inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0}
		got, e := r.ForScope(scope)
		if e != nil {
			t.Fatal(e)
		}
		want, e := baseline.ForScope(scope)
		if e != nil {
			t.Fatal(e)
		}
		if got.Status != want.Status || !reflect.DeepEqual(purls(got), purls(want)) || len(got.Document.Relations) != len(want.Document.Relations) {
			t.Fatalf("scope %d changed facts or coverage", mask)
		}
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("source snapshot: status=%s inputs=%d projects=%d matching=%d nodes=%d relations=%d declarations=%d JSON=%d bytes", r.Status, len(r.Document.Analysis.Inputs), len(r.Document.Analysis.Projects), len(purls(r)), len(r.Document.Nodes), len(r.Document.Relations), len(r.Document.Declarations), len(data))
}

func purls(r inventory.Result) []string {
	var values []string
	for _, c := range inventory.ForMatching(r.Document).Components {
		values = append(values, c.PURL)
	}
	slices.Sort(values)
	return values
}
