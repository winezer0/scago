package npmlock_test

import (
	"encoding/json"
	"io/fs"
	"path"
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmsource"
)

// Check input facts, independently of how many scope paths the graph expands.
// This checks observation retention; ancestor resolution uses the existing
// fixture expectations rather than a second resolver in the test harness.
func auditLegacyFacts(t *testing.T, sources fs.FS, entry string, result inventory.Result) {
	t.Helper()
	data, err := fs.ReadFile(sources, entry)
	if err != nil {
		t.Fatal(err)
	}
	var lock struct {
		Dependencies map[string]json.RawMessage `json:"dependencies"`
	}
	if err = json.Unmarshal(data, &lock); err != nil {
		t.Fatal(err)
	}
	versions, requirements := map[string]string{}, map[[3]string]bool{}
	var walk func(string, map[string]json.RawMessage)
	walk = func(base string, deps map[string]json.RawMessage) {
		for name, raw := range deps {
			var record struct {
				Version      string                     `json:"version"`
				Requires     map[string]string          `json:"requires"`
				Dependencies map[string]json.RawMessage `json:"dependencies"`
			}
			if !npmsource.ValidIdentity(name, "0.0.0") || string(raw) == "null" || json.Unmarshal(raw, &record) != nil {
				continue
			}
			key := path.Join(base, "node_modules", name)
			versions[key] = ""
			if npmsource.ValidIdentity(name, record.Version) {
				versions[key] = record.Version
			}
			for dependency, expression := range record.Requires {
				requirements[[3]string{key, dependency, expression}] = true
			}
			walk(key, record.Dependencies)
		}
	}
	walk("", lock.Dependencies)
	components := map[string]inventory.Component{}
	for _, c := range result.Document.Components {
		components[c.ID] = c
	}
	for _, c := range result.Document.ProjectComponents {
		components[c.ID] = c
	}
	observed := map[string]string{}
	for _, n := range result.Document.Nodes {
		if n.Project {
			continue
		}
		key := n.Context["npm_install_path"]
		if version, known := versions[key]; !known {
			t.Fatal("unexpected installation", key)
		} else if version != "" && components[n.ComponentID].Version != version {
			t.Fatal("selected lock version changed", key)
		}
		observed[key] = versions[key]
	}
	if !reflect.DeepEqual(versions, observed) {
		t.Fatalf("installation loss: input=%d output=%d", len(versions), len(observed))
	}
	declared := map[[3]string]bool{}
	declarations := append([]inventory.Declaration(nil), result.Document.Declarations...)
	for _, c := range components {
		declarations = append(declarations, c.Declarations...)
	}
	for _, d := range declarations {
		for _, e := range d.Evidence {
			if e.Kind == inventory.EvidenceLockfile {
				declared[[3]string{e.NodeID, e.OriginalName, d.Version}] = true
			}
		}
	}
	for req := range requirements {
		if !declared[req] {
			t.Fatal("original requires lost", req)
		}
	}
	t.Logf("v1 raw facts retained: installations=%d requires=%d", len(versions), len(requirements))
}

type withoutManifest struct {
	fs.FS
	manifest string
}

func (f withoutManifest) Open(name string) (fs.File, error) {
	if name == f.manifest {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return f.FS.Open(name)
}

func verifyLegacyExternalSnapshot(t *testing.T, sources fs.FS, entry string, full inventory.Result) {
	t.Helper()
	auditLegacyFacts(t, sources, entry, full)
	files := withoutManifest{sources, path.Join(path.Dir(entry), "package.json")}
	lockOnly := verifySnapshot(t, files, entry)
	auditLegacyFacts(t, files, entry, lockOnly)
	projects := map[string]bool{}
	for _, n := range lockOnly.Document.Nodes {
		if n.Project {
			projects[n.ID] = true
			continue
		}
		if n.Directness != inventory.DirectnessUnknown || n.Context["npm_scope"] != "" {
			t.Fatal("lock-only inferred a root path", n.ID)
		}
	}
	for _, e := range lockOnly.Document.Relations {
		if projects[e.From] {
			t.Fatal("lock-only fabricated a root edge")
		}
	}
	if lockOnly.Status != inventory.StatusPartial {
		t.Fatal("missing root declarations became complete")
	}
}
