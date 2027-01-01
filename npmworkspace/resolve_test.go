package npmworkspace

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

const rootManifest = `{"name":"root","version":"1.0.0","workspaces":["packages/*"]}`
const childManifest = `{"name":"child","version":"1.0.0","dependencies":{"a":"^1.0.0"}}`
const workspaceLock = `{"lockfileVersion":3,"packages":{"":{"name":"root","version":"1.0.0","dependencies":{"child":"file:packages/child"}},"packages/child":{"name":"child","version":"1.0.0","dependencies":{"a":"^1.0.0"}},"node_modules/child":{"resolved":"packages/child","link":true},"node_modules/a":{"version":"1.2.0"}}}`
const independentLock = `{"lockfileVersion":3,"packages":{"":{"name":"independent","version":"1.0.0","dependencies":{"a":"^2.0.0"}},"node_modules/a":{"version":"2.1.0"}}}`

func snapshotOf(inputs map[string]string) fstest.MapFS {
	source := fstest.MapFS{}
	for name, data := range inputs {
		source[name] = &fstest.MapFile{Data: []byte(data), Mode: 0444}
	}
	return source
}

func verified(t *testing.T, source fs.FS, options Options) (inventory.Result, error) {
	t.Helper()
	r, err := Resolve(context.Background(), source, options)
	verifyPublished(t, r)
	return r, err
}

func verifyPublished(t *testing.T, r inventory.Result) {
	t.Helper()
	if e := r.Validate(); e != nil {
		t.Fatalf("invalid result: %v", e)
	}
	data, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	var roundtrip inventory.Result
	if e = json.Unmarshal(data, &roundtrip); e != nil {
		t.Fatal(e)
	}
	reencoded, e := json.Marshal(roundtrip)
	if e != nil || string(reencoded) != string(data) {
		t.Fatal("JSON roundtrip changed result")
	}
	bound, e := r.WithOrigin(inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: "consumer", InputFingerprint: "explicit"})
	if e != nil {
		t.Fatal(e)
	}
	for mask := 0; mask < 8; mask++ {
		view, e := bound.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
		if e != nil {
			t.Fatalf("scope %d: %v", mask, e)
		}
		if e = view.Validate(); e != nil {
			t.Fatal(e)
		}
	}
}

func inputByPath(t *testing.T, r inventory.Result, name string) inventory.AnalysisInput {
	t.Helper()
	for _, input := range r.Document.Analysis.Inputs {
		if input.Path == name {
			return input
		}
	}
	t.Fatalf("missing input %s", name)
	return inventory.AnalysisInput{}
}

func TestProjectDiscoveryAndOwnership(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		inputs                             map[string]string
		projects, declarations, candidates int
		status                             string
		wantError                          bool
	}{
		{"independent_without_root_manifest", map[string]string{"frontend/package.json": childManifest, "backend/package-lock.json": independentLock}, 2, 1, 1, inventory.StatusPartial, false},
		{"covered_workspace_and_independent_project", map[string]string{"package.json": `{"name":"root","version":"1.0.0","workspaces":["packages/*"],"dependencies":{"child":"file:packages/child"}}`, "package-lock.json": workspaceLock, "packages/child/package.json": childManifest, "backend/package-lock.json": independentLock}, 2, 0, 3, inventory.StatusComplete, false},
		{"bad_lock_keeps_member_and_other_project", map[string]string{"package.json": rootManifest, "package-lock.json": "{", "packages/child/package.json": childManifest, "backend/package-lock.json": independentLock}, 4, 1, 1, inventory.StatusPartial, true},
		{"missing_lock_keeps_root_and_member", map[string]string{"package.json": rootManifest, "packages/child/package.json": childManifest}, 2, 1, 0, inventory.StatusPartial, false},
		{"workspace_absent_from_lock", map[string]string{"package.json": rootManifest, "package-lock.json": independentLock, "packages/child/package.json": childManifest}, 2, 2, 1, inventory.StatusPartial, false},
		{"lock_only", map[string]string{"package-lock.json": independentLock}, 1, 0, 1, inventory.StatusComplete, false},
		{"bad_lock_is_not_missing_lock", map[string]string{"package.json": childManifest, "package-lock.json": "{"}, 2, 1, 0, inventory.StatusPartial, true},
		{"bad_manifest_preserves_other_project", map[string]string{"broken/package.json": "{", "good/package-lock.json": independentLock}, 2, 0, 1, inventory.StatusPartial, true},
		{"shrinkwrap_precedes_package_lock", map[string]string{"package-lock.json": "{", "npm-shrinkwrap.json": independentLock}, 1, 0, 1, inventory.StatusComplete, false},
		{"other_manager_manifest_only", map[string]string{"package.json": childManifest, "pnpm-lock.yaml": "ignored"}, 1, 1, 0, inventory.StatusPartial, false},
		{"other_manager_lock_only", map[string]string{"yarn.lock": "ignored"}, 0, 0, 0, inventory.StatusPartial, false},
		{"other_manager_with_npm", map[string]string{"pnpm-lock.yaml": "ignored", "package-lock.json": independentLock}, 1, 0, 1, inventory.StatusPartial, false},
		{"empty_snapshot", map[string]string{}, 0, 0, 0, inventory.StatusComplete, false},
		{"empty_workspace_closure", map[string]string{"package.json": rootManifest, "packages/child/package.json": `{"name":"child"}`}, 2, 0, 0, inventory.StatusComplete, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := verified(t, snapshotOf(tc.inputs), Options{Root: "."})
			if (err != nil) != tc.wantError {
				t.Fatalf("error %v", err)
			}
			if r.Status != tc.status || len(r.Document.Analysis.Projects) != tc.projects || len(r.Document.Declarations) != tc.declarations || len(inventory.ForMatching(r.Document).Components) != tc.candidates {
				t.Fatalf("status=%s projects=%d declarations=%d candidates=%d; diagnostics=%+v", r.Status, len(r.Document.Analysis.Projects), len(r.Document.Declarations), len(inventory.ForMatching(r.Document).Components), r.AllDiagnostics())
			}
			if strings.Contains(tc.name, "workspace") && tc.inputs["packages/child/package.json"] != "" {
				input := inputByPath(t, r, "packages/child/package.json")
				if !reflect.DeepEqual(input.Owners, []string{"package.json"}) {
					t.Fatalf("owners %+v", input)
				}
				if tc.name == "covered_workspace_and_independent_project" && input.Role != inventory.InputModule {
					t.Fatalf("member parsed twice: %+v", input)
				}
			}
		})
	}
}

func TestIndependentGraphsDoNotCrossLink(t *testing.T) {
	source := snapshotOf(map[string]string{"a/package-lock.json": independentLock, "b/package-lock.json": independentLock})
	r, err := verified(t, source, Options{Root: "."})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Document.Graphs) != 2 || len(r.Document.Nodes) != 4 || len(r.Document.Relations) != 2 {
		t.Fatalf("graph counts %+v", r.Document)
	}
	if len(inventory.ForMatching(r.Document).Components) != 1 {
		t.Fatal("matching identities were not shared")
	}
	if !reflect.DeepEqual(r.Document.Components[0].SourceEngines, []string{analyzer}) {
		t.Fatal("filenames leaked into engine IDs")
	}
	data, _ := json.Marshal(r)
	second, err := Resolve(context.Background(), source, Options{Root: "."})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := json.Marshal(second)
	if string(data) != string(other) {
		t.Fatal("unstable output")
	}
}

func TestNestedLockKeepsEverySelection(t *testing.T) {
	source := snapshotOf(map[string]string{
		"package.json":                     `{"name":"root","version":"1.0.0","workspaces":["packages/*"],"dependencies":{"child":"file:packages/child"}}`,
		"package-lock.json":                workspaceLock,
		"packages/child/package.json":      childManifest,
		"packages/child/package-lock.json": `{"lockfileVersion":3,"packages":{"":{"name":"child","version":"1.0.0","dependencies":{"a":"^1.0.0"}},"node_modules/a":{"version":"1.2.0"}}}`,
	})
	r, err := verified(t, source, Options{Root: "."})
	if err != nil || r.Status != inventory.StatusComplete || len(r.Document.Analysis.Projects) != 2 {
		t.Fatalf("%s %v", r.Status, err)
	}
	input := inputByPath(t, r, "packages/child/package.json")
	if len(input.Selections) != 2 || len(input.Owners) != 1 {
		t.Fatalf("selections lost: %+v", input)
	}
	for _, project := range r.Document.Analysis.Projects {
		found := false
		for _, module := range project.Modules {
			found = found || module == input.Path
		}
		if !found {
			t.Fatal("missing project member", project)
		}
	}
}

func TestScopeKeepsOnlyOwnedGaps(t *testing.T) {
	r, err := verified(t, snapshotOf(map[string]string{"a/package.json": `{"name":"a","devDependencies":{"d":"^1"}}`, "b/package-lock.json": independentLock}), Options{Root: "."})
	if err != nil || r.Status != inventory.StatusPartial {
		t.Fatalf("%s %v", r.Status, err)
	}
	view, err := r.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil || view.Status != inventory.StatusComplete || len(view.Document.Declarations) != 0 || len(inventory.ForMatching(view.Document).Components) != 1 {
		t.Fatalf("view=%+v error=%v", view, err)
	}
}

func TestExplicitSubrootAndExcludedTrees(t *testing.T) {
	source := snapshotOf(map[string]string{"repo/package-lock.json": independentLock, "outside/package.json": "{", "repo/node_modules/a/package.json": "{", "repo/.git/package.json": "{", "repo/.svn/package.json": "{", "repo/.hg/package.json": "{"})
	r, err := verified(t, source, Options{Root: "repo"})
	if err != nil || r.Status != inventory.StatusComplete || len(r.Document.Analysis.Inputs) != 2 || inputByPath(t, r, "node_modules").Role != inventory.InputExcluded {
		t.Fatalf("%s %v %+v", r.Status, err, r.Document.Analysis)
	}
	if inputByPath(t, r, "package-lock.json").Snapshot == "" {
		t.Fatal("missing input fingerprint")
	}
}

func TestOptionsAndCancellation(t *testing.T) {
	for _, o := range []Options{{}, {Root: "../escape"}, {Root: "a\\b"}, {Root: ".", MaxBytes: -1}, {Root: ".", MaxInputs: DefaultMaxInputs + 1}, {Root: ".", MaxDepth: -1}, {Root: ".", MaxEntries: -1}} {
		r, err := Resolve(context.Background(), fstest.MapFS{}, o)
		if err == nil || r.Status != inventory.StatusFailed {
			t.Fatalf("%+v %s %v", o, r.Status, err)
		}
	}
	r, err := Resolve(nil, nil, Options{Root: "."})
	if !errors.Is(err, ErrInput) || r.Status != inventory.StatusFailed {
		t.Fatalf("nil: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err = Resolve(ctx, snapshotOf(map[string]string{"package-lock.json": independentLock}), Options{Root: "."})
	if !errors.Is(err, context.Canceled) || r.Status == inventory.StatusComplete {
		t.Fatalf("cancel: %s %v", r.Status, err)
	}
}
