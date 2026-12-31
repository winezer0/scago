package npmlock_test

import (
	"context"
	"io/fs"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

type observedFS struct {
	fs.FS
	opened []string
}

func (f *observedFS) Open(name string) (fs.File, error) {
	f.opened = append(f.opened, name)
	return f.FS.Open(name)
}

func TestOnlyExplicitSnapshotInputsRead(t *testing.T) {
	files := fixture(t, 3)
	files[".npmrc"] = &fstest.MapFile{Data: []byte("must never be read")}
	files["node_modules/a/package.json"] = &fstest.MapFile{Data: []byte("not a manifest")}
	observed := &observedFS{FS: files}
	r := resolve(t, observed)
	if !reflect.DeepEqual(observed.opened, []string{"package-lock.json", "package.json", "packages/ws/package.json"}) {
		t.Fatal(observed.opened)
	}
	before := r.Origin.InputFingerprint
	files["package.json"].Data = append(files["package.json"].Data, ' ')
	r = resolve(t, files)
	if r.Origin.InputFingerprint == before {
		t.Fatal("manifest snapshot was omitted from identity")
	}
}

func TestConflictingInferredAliasNamesStayUnknown(t *testing.T) {
	files := lockFS(`"dependencies":{"a":"*","b":"*"}`, `,"node_modules/a":{"version":"1.0.0","dependencies":{"alias":"npm:first@^1"}},"node_modules/b":{"version":"1.0.0","dependencies":{"alias":"npm:second@^1"}},"node_modules/alias":{"version":"1.0.0"}`)
	r := resolve(t, files)
	if r.Status != inventory.StatusPartial || len(named(r, "first")) != 0 || len(named(r, "second")) != 0 {
		t.Fatal(r)
	}
	alias := named(r, "alias")
	if len(alias) != 1 || alias[0].PURL != "" {
		t.Fatal(alias)
	}
}

func TestWorkspaceLinkChainAndScopedNearest(t *testing.T) {
	files := lockFS(`"dependencies":{"ws":"file:packages/ws","a":"^1"}`, `,"node_modules/ws":{"link":true,"resolved":"links/ws"},"links/ws":{"link":true,"resolved":"packages/ws"},"packages/ws":{"name":"ws","version":"1.0.0"},"node_modules/a":{"version":"1.0.0","dependencies":{"@s/b":"^2"}},"node_modules/a/node_modules/@s/b":{"version":"2.0.0"},"node_modules/@s/b":{"version":"1.0.0"}`)
	r := resolve(t, files)
	ids := map[string]string{}
	for _, n := range r.Document.Nodes {
		ids[n.ID] = n.Context["npm_install_path"]
	}
	found := false
	for _, e := range r.Document.Relations {
		if ids[e.From] == "node_modules/a" && ids[e.To] == "node_modules/a/node_modules/@s/b" {
			found = true
		}
	}
	if !found {
		t.Fatal("nearest scoped installation was not selected")
	}
	for _, n := range r.Document.Nodes {
		if n.Context["npm_install_path"] == "node_modules/ws" && n.Context["npm_lock_record"] != "packages/ws" {
			t.Fatal(n)
		}
	}
}

type cancelFS struct {
	fs.FS
	cancel context.CancelFunc
}

func (f cancelFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	f.cancel()
	return file, err
}
func TestCancellationAfterOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r, err := npmlock.Resolve(ctx, cancelFS{fixture(t, 3), cancel}, npmlock.Options{Path: "package-lock.json"})
	if err == nil || r.Status != inventory.StatusFailed {
		t.Fatalf("%v %s", err, r.Status)
	}
}

func TestLinkDeclarationTargetMustMatch(t *testing.T) {
	files := lockFS(`"dependencies":{"ws":"file:packages/other"}`, `,"node_modules/ws":{"link":true,"resolved":"packages/ws"},"packages/ws":{"name":"ws","version":"1.0.0"}`)
	r := resolve(t, files)
	if r.Status != inventory.StatusPartial || len(named(r, "ws")) != 1 {
		t.Fatal(r)
	}
	found := false
	for _, d := range r.AllDiagnostics() {
		found = found || d.Code == "npm_lock_requirement_unverified"
	}
	if !found {
		t.Fatal("file declaration was accepted for a different linked target")
	}
}
