package npmlock_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

func fixture(t *testing.T, version int) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	err := fs.WalkDir(os.DirFS("../testdata/npm_projects/lock-graph"), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile("../testdata/npm_projects/lock-graph/" + name)
		if err == nil {
			files[name] = &fstest.MapFile{Data: data}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(files["package-lock.json"].Data, &value); err != nil {
		t.Fatal(err)
	}
	value["lockfileVersion"] = version
	if version == 2 {
		value["dependencies"] = map[string]any{"legacy-table-only": map[string]any{"version": "99.0.0"}}
	}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	files["package-lock.json"] = &fstest.MapFile{Data: data}
	return files
}

func resolve(t *testing.T, files fs.FS) inventory.Result {
	t.Helper()
	r, err := npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock.json"})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	return r
}

func named(r inventory.Result, name string) []inventory.Component {
	var out []inventory.Component
	for _, c := range append(append([]inventory.Component{}, r.Document.Components...), r.Document.ProjectComponents...) {
		if c.Name == name {
			out = append(out, c)
		}
	}
	return out
}

func TestLockGraphVersionsAndReadback(t *testing.T) {
	for _, version := range []int{2, 3} {
		t.Run(string(rune('0'+version)), func(t *testing.T) {
			files := fixture(t, version)
			r := resolve(t, files)
			if r.Status != inventory.StatusComplete {
				t.Fatalf("%s %+v", r.Status, r.AllDiagnostics())
			}
			if len(named(r, "real")) != 1 || len(named(r, "legacyalias")) != 0 || len(named(r, "shared")) != 2 || len(named(r, "legacy-table-only")) != 0 {
				t.Fatalf("identities: %+v", r.Document.Components)
			}
			if len(r.Document.ProjectComponents) != 2 {
				t.Fatalf("workspace roots: %+v", r.Document.ProjectComponents)
			}
			encoded, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			var read inventory.Result
			if err = json.Unmarshal(encoded, &read); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(r, read) {
				t.Fatal("result did not round trip")
			}
			if !reflect.DeepEqual(r, resolve(t, files)) {
				t.Fatal("nondeterministic result")
			}
			if len(r.Document.Decisions) != 2 {
				t.Fatalf("overrides: %+v", r.Document.Decisions)
			}
			for _, d := range r.Document.Decisions {
				if d.Effective != "" {
					t.Fatal("override was treated as applied")
				}
			}
		})
	}
}

func TestSharedCyclesAndScope(t *testing.T) {
	r := resolve(t, fixture(t, 3))
	byPath := map[string][]inventory.Node{}
	for _, n := range r.Document.Nodes {
		byPath[n.Context["npm_install_path"]] = append(byPath[n.Context["npm_install_path"]], n)
	}
	if len(byPath["node_modules/shared"]) != 2 || len(byPath["node_modules/leaf"]) != 2 {
		t.Fatal("shared production/development occurrences collapsed")
	}
	a, b := byPath["node_modules/a"][0], byPath["node_modules/b"][0]
	edges := map[[2]string]bool{}
	for _, e := range r.Document.Relations {
		edges[[2]string{e.From, e.To}] = true
	}
	if !edges[[2]string{a.ID, b.ID}] || !edges[[2]string{b.ID, a.ID}] {
		t.Fatal("cycle-closing relation lost")
	}
	for mask := range 8 {
		scope := inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0}
		view, err := r.ForScope(scope)
		if err != nil {
			t.Fatal(err)
		}
		if len(named(view, "shared")) != 2 && !scope.DirectOnly {
			t.Fatal("production shared identity dropped")
		}
		if scope.ExcludeDev && (len(named(view, "tool")) != 0 || len(named(view, "wsdev")) != 0) {
			t.Fatal("development path retained")
		}
		if scope.ExcludeDev && !scope.DirectOnly && len(named(view, "leaf")) != 1 {
			t.Fatal("production shared descendant lost")
		}
		if scope.DirectOnly && len(named(view, "leaf")) != 0 {
			t.Fatal("transitive leaf retained as direct")
		}
	}
	matching := inventory.ForMatching(r.Document)
	matchedWorkspace := false
	for _, c := range matching.Components {
		matchedWorkspace = matchedWorkspace || c.Name == "ws" && c.Version == "1.0.0"
	}
	if !matchedWorkspace {
		t.Fatal("consumed workspace identity lost from matching")
	}
}

func TestLockOnlyAndNestedEntry(t *testing.T) {
	files := fixture(t, 3)
	delete(files, "package.json")
	delete(files, "packages/ws/package.json")
	if r := resolve(t, files); r.Status != inventory.StatusComplete {
		t.Fatal(r.AllDiagnostics())
	}
	nested := fstest.MapFS{}
	for name, f := range files {
		nested["project/"+name] = f
	}
	r, err := npmlock.Resolve(context.Background(), nested, npmlock.Options{Path: "project/package-lock.json"})
	if err != nil || r.Status != inventory.StatusComplete {
		t.Fatalf("%v %+v", err, r)
	}
}
