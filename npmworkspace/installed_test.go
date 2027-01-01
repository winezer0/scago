package npmworkspace

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npminstalled"
	"github.com/winezer0/scago/sbom"
)

const installedA = `{"name":"a","version":"1.3.0"}`

func TestSourceSelectionPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name, lock, version, role, status string
		wantError, wantInstalled          bool
	}{
		{"lock_wins", strings.ReplaceAll(strings.ReplaceAll(independentLock, "independent", "app"), "^2.0.0", "*"), "2.1.0", inventory.InputExcluded, inventory.StatusComplete, false, false},
		{"bad_lock_never_falls_back", "{", "", inventory.InputExcluded, inventory.StatusPartial, true, false},
		{"installed_without_lock", "", "1.3.0", inventory.InputModule, inventory.StatusComplete, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := &tracedInstallation{MapFS: snapshotOf(map[string]string{
				"package.json":                `{"name":"app","version":"1.0.0","dependencies":{"a":"*"}}`,
				"node_modules/a/package.json": installedA,
			})}
			if tc.lock != "" {
				source.MapFS[lockName] = &fstest.MapFile{Data: []byte(tc.lock)}
			}
			r, err := verified(t, source, Options{Root: "."})
			if (err != nil) != tc.wantError || r.Status != tc.status {
				t.Fatalf("%s %v", r.Status, err)
			}
			components := inventory.ForMatching(r.Document).Components
			if tc.version == "" {
				if len(components) != 0 {
					t.Fatal("bad lock fell back", components)
				}
			} else if len(components) != 1 || components[0].Version != tc.version {
				t.Fatal("wrong selected version", components)
			}
			if source.installReads > 0 != tc.wantInstalled {
				t.Fatalf("installed reads=%d", source.installReads)
			}
			input := inputByPath(t, r, modulesName)
			if input.Role != tc.role {
				t.Fatal(input)
			}
			if tc.wantInstalled && components[0].VersionSource != "installed_manifest" {
				t.Fatal("wrong version provenance")
			}
		})
	}
}

type tracedInstallation struct {
	fstest.MapFS
	installReads int
	failClose    string
}

func (s *tracedInstallation) Open(name string) (fs.File, error) {
	if strings.Contains(name, modulesName) {
		s.installReads++
	}
	f, err := s.MapFS.Open(name)
	if err == nil && name == s.failClose {
		return &faultFile{File: f, close: true}, nil
	}
	return f, err
}

func TestInstalledSourceFactsAndFingerprint(t *testing.T) {
	source := snapshotOf(map[string]string{
		"package.json":                    `{"name":"app","dependencies":{"a":"*"}}`,
		"node_modules/a/package.json":     `{"name":"a","version":"1.0.0","dependencies":{"b":"*"}}`,
		"node_modules/b/package.json":     `{"name":"b","version":"1.0.0"}`,
		"node_modules/extra/package.json": `{"name":"extra","version":"2.0.0"}`,
	})
	r, err := verified(t, source, Options{Root: "."})
	if err != nil || r.Status != inventory.StatusPartial || len(purls(r)) != 3 || len(r.Document.Analysis.Projects) != 1 {
		t.Fatalf("%s %v %+v", r.Status, err, r.Document.Analysis)
	}
	data, err := sbom.MarshalCycloneDXResult(r)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sbom.Parse(data, sbom.FormatCycloneDXJSON, "source.cdx.json", 0, 0)
	gap := false
	for _, d := range parsed.Document.Diagnostics {
		gap = gap || d.Incomplete()
	}
	if err != nil || !reflect.DeepEqual(purls(r), purls(inventory.Result{Document: parsed.Document})) || !gap {
		t.Fatal("SBOM lost candidates or coverage", err)
	}
	// Installed manifests are graph inputs, never independent source projects.
	if len(r.Document.Analysis.Inputs) != 2 {
		t.Fatal(r.Document.Analysis)
	}
	direct, err := r.ForScope(inventory.Scope{DirectOnly: true})
	if err != nil || len(purls(direct)) != 2 {
		t.Fatalf("direct facts: %+v %v", purls(direct), err)
	}
	again, err := verified(t, source, Options{Root: "."})
	if err != nil || !reflect.DeepEqual(r, again) {
		t.Fatal("unstable observation", err)
	}
	source["node_modules/extra/package.json"].Data = []byte(`{"name":"extra","version":"2.1.0"}`)
	changed, err := verified(t, source, Options{Root: "."})
	if err != nil || changed.Origin.InputFingerprint == r.Origin.InputFingerprint {
		t.Fatal("installation omitted from fingerprint", err)
	}
	delete(source, "package.json")
	orphan, err := verified(t, source, Options{Root: "."})
	if err != nil || len(purls(orphan)) != 3 || orphan.Status != inventory.StatusPartial {
		t.Fatal("detached installation facts lost", err)
	}
}

func TestMixedInstalledAndLockedProjects(t *testing.T) {
	source := snapshotOf(map[string]string{
		"locked/package-lock.json":             independentLock,
		"observed/package.json":                `{"name":"observed","dependencies":{"a":"*"}}`,
		"observed/node_modules/a/package.json": `{"name":"a","version":"1.0.0","dependencies":{"missing":"*"}}`,
		"declared/package.json":                `{"name":"declared","devDependencies":{"unresolved":"*"}}`,
	})
	r, err := verified(t, source, Options{Root: "."})
	if err != nil || r.Status != inventory.StatusPartial || len(r.Document.Analysis.Projects) != 3 || len(purls(r)) != 2 {
		t.Fatal("mixed source selection", err, r.Document.Analysis)
	}
	view, err := r.ForScope(inventory.Scope{DirectOnly: true, ExcludeDev: true})
	if err != nil || view.Status != inventory.StatusComplete || len(purls(view)) != 2 || len(view.Document.Declarations) != 0 {
		t.Fatal("filtered descendant gap retained", err, view.AllDiagnostics())
	}
	if len(r.Document.Graphs) != 3 {
		t.Fatal("independent project graphs lost")
	}
}

func TestInstalledSourceLimitsAndFailures(t *testing.T) {
	for _, options := range []Options{{Root: ".", MaxEntries: 8}, {Root: ".", MaxBytes: len(childManifest) + 2}, {Root: ".", MaxInputs: 1}} {
		source := snapshotOf(map[string]string{"package.json": childManifest, "node_modules/a/package.json": installedA})
		r, err := verified(t, source, options)
		if !errors.Is(err, ErrLimit) || r.Status == inventory.StatusComplete {
			t.Fatalf("limit %+v: %s %v", options, r.Status, err)
		}
	}
	// Failed installed reads consume the same shared budget as successful files.
	source := &tracedInstallation{MapFS: snapshotOf(map[string]string{
		"package.json":                childManifest,
		"node_modules/a/package.json": installedA,
		"node_modules/b/package.json": installedA,
	}), failClose: "node_modules/a/package.json"}
	r, err := verified(t, source, Options{Root: ".", MaxBytes: len(childManifest) + len(installedA) + 2})
	if !errors.Is(err, ErrLimit) || r.Status == inventory.StatusComplete || len(purls(r)) != 0 {
		t.Fatalf("failed-read budget: %s %v %+v", r.Status, err, purls(r))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err = Resolve(ctx, source, Options{Root: "."})
	if !errors.Is(err, context.Canceled) || r.Status == inventory.StatusComplete {
		t.Fatal("cancel hidden", err)
	}
	// An FS without link inspection cannot establish safe installation reads.
	r, err = verified(t, struct{ fs.FS }{source}, Options{Root: "."})
	if !errors.Is(err, ErrInput) || r.Status != inventory.StatusFailed {
		t.Fatal("unsafe fallback", r.Status, err)
	}
}

func TestInstalledSubrootLinks(t *testing.T) {
	source := snapshotOf(map[string]string{
		"repo/package.json":            `{"name":"app","dependencies":{"a":"*"}}`,
		"repo/packages/a/package.json": installedA,
		"outside/package.json":         `{"name":"escape","version":"9.0.0"}`,
	})
	source["repo/node_modules/a"] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("../packages/a")}
	r, err := verified(t, source, Options{Root: "repo"})
	if err != nil || len(purls(r)) != 1 {
		t.Fatalf("confined subroot link: %s %v %+v", r.Status, err, r.AllDiagnostics())
	}
	for _, target := range []string{"../../outside", "/outside", "a", "../missing"} {
		source["repo/node_modules/a"].Data = []byte(target)
		r, err = verified(t, source, Options{Root: "repo"})
		if err != nil || r.Status != inventory.StatusPartial || len(purls(r)) != 0 {
			t.Fatalf("unsafe %s: %s %v", target, r.Status, err)
		}
	}
}

func TestNativeInstalledSourceMatchesExplicitAdapter(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{"repo/package.json": childManifest, "repo/node_modules/a/package.json": installedA} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	confined, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer confined.Close()
	r, err := verified(t, confined.FS(), Options{Root: "repo"})
	if err != nil {
		t.Fatal(err)
	}
	managed, err := Analyze(context.Background(), root, Options{Root: "repo"})
	if err != nil || !reflect.DeepEqual(managed, r) {
		t.Fatal("managed installation differs from the borrowed snapshot", err)
	}
	sub, err := os.OpenRoot(filepath.Join(root, "repo"))
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	baseline, err := npminstalled.Resolve(context.Background(), sub.FS(), npminstalled.Options{Path: manifestName})
	if err != nil || !reflect.DeepEqual(purls(r), purls(baseline)) || r.Status != baseline.Status || len(r.Document.Relations) != len(baseline.Document.Relations) {
		t.Fatal("source adapter changed installed facts", err)
	}
	// A broken nearer manifest must retain declarations, never infer its version.
	if err := os.WriteFile(filepath.Join(root, "repo/node_modules/a/package.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err = verified(t, confined.FS(), Options{Root: "repo"})
	if err != nil || r.Status != inventory.StatusPartial || len(purls(r)) != 0 || len(r.Document.Declarations) == 0 {
		t.Fatal("bad installation hidden", err)
	}
	managed, err = Analyze(context.Background(), root, Options{Root: "repo"})
	if err != nil || !reflect.DeepEqual(managed, r) {
		t.Fatal("managed installation concealed broken metadata", err)
	}
}
