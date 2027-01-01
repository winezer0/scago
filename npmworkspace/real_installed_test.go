package npmworkspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	packageurl "github.com/package-url/packageurl-go"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npminstalled"
	"github.com/winezer0/scago/npmlock"
)

// Inputs are opt-in, read-only snapshots. An installer's index is supporting
// evidence; absent records are not treated as physical installations.
func TestExternalInstalledSnapshot(t *testing.T) {
	dir := os.Getenv("SCAGO_NPM_INSTALLED_ROOT")
	if dir == "" {
		t.Skip("SCAGO_NPM_INSTALLED_ROOT not configured")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	source := root.FS().(fs.ReadLinkFS)
	before, expected, absent := installedSnapshotFacts(t, source)
	baseline, err := npminstalled.Resolve(context.Background(), source, npminstalled.Options{Path: manifestName})
	if err != nil {
		t.Fatal(err)
	}
	checkInstalledIndex(t, baseline, expected, absent)
	if err := baseline.Validate(); err != nil {
		t.Fatal(err)
	}
	// Mask only root locks through a read-only view; never delete or rewrite the
	// project's files to force the source selector's no-lock path.
	view := withoutRootLocks{source}
	r, err := verified(t, view, Options{Root: "."})
	if err != nil || r.Status != baseline.Status || !reflect.DeepEqual(purls(r), purls(baseline)) {
		t.Fatal("installed source selection changed facts or coverage", err)
	}
	if len(r.Document.Analysis.Projects) != 1 || inputByPath(t, r, modulesName).Role != inventory.InputModule {
		t.Fatal("installation became independent source projects")
	}
	if !reflect.DeepEqual(graphFacts(t, r, manifestName), graphFacts(t, baseline, manifestName)) {
		t.Fatal("installed graph changed through source composition")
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
		if got.Status != want.Status || !reflect.DeepEqual(purls(got), purls(want)) || !reflect.DeepEqual(graphFacts(t, got, manifestName), graphFacts(t, want, manifestName)) {
			t.Fatalf("scope %d changed installed facts", mask)
		}
		checkSnapshotSBOM(t, got)
	}
	limited, err := npminstalled.Resolve(context.Background(), source, npminstalled.Options{Path: manifestName, MaxRelations: 1})
	if !errors.Is(err, npminstalled.ErrLimit) || limited.Status != inventory.StatusPartial || len(limited.Document.Relations) > 1 || !reflect.DeepEqual(purls(limited), purls(baseline)) {
		t.Fatal("relation limit lost installed identities", err)
	}
	checkInstalledIndex(t, limited, expected, absent)
	if err := limited.Validate(); err != nil {
		t.Fatal(err)
	}
	again, err := Resolve(context.Background(), view, Options{Root: "."})
	if err != nil || !reflect.DeepEqual(r, again) {
		t.Fatal("installation changed or result is nondeterministic", err)
	}
	// The unchanged original view must select its real lock and exclude disk facts.
	locked, err := verified(t, source, Options{Root: "."})
	if err != nil || inputByPath(t, locked, modulesName).Role != inventory.InputExcluded {
		t.Fatal("real lock did not retain precedence", err)
	}
	lockBaseline, err := npmlock.Resolve(context.Background(), source, npmlock.Options{Path: lockName})
	if err != nil || locked.Status != lockBaseline.Status || !reflect.DeepEqual(graphFacts(t, locked, lockName), graphFacts(t, lockBaseline, lockName)) {
		t.Fatal("real lock graph changed", err)
	}
	managed, err := Analyze(context.Background(), dir, Options{})
	if err != nil || !reflect.DeepEqual(locked, managed) {
		t.Fatal("managed directory changed the real source selection", err)
	}
	after, _, _ := installedSnapshotFacts(t, source)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("input snapshot changed during acceptance")
	}
	codes := map[string]int{}
	for _, d := range r.AllDiagnostics() {
		codes[d.Code]++
	}
	t.Logf("installed snapshot: positions=%d absent index records=%d matching=%d nodes=%d relations=%d status=%s diagnostic groups=%v", len(expected), len(absent), len(purls(r)), len(r.Document.Nodes), len(r.Document.Relations), r.Status, codes)
	t.Logf("input SHA256: manifest=%s lock=%s installed-index=%s", before[manifestName], before[lockName], before["node_modules/.package-lock.json"])
	logSnapshotCoverage(t, r)
}

// Independently enumerate physical package metadata. The installer index may be
// stale in either direction; it must not define the parser's expected output.
func installedSnapshotFacts(t *testing.T, source fs.FS) (map[string]string, map[string]string, []string) {
	t.Helper()
	hashes := map[string]string{}
	indexName := "node_modules/.package-lock.json"
	var index struct {
		Packages map[string]json.RawMessage `json:"packages"`
	}
	if err := json.Unmarshal(snapshotBytes(t, source, indexName, hashes), &index); err != nil {
		t.Fatal(err)
	}
	if len(index.Packages) == 0 {
		t.Fatal("installed index contains no positions")
	}
	for _, name := range []string{manifestName, lockName} {
		snapshotBytes(t, source, name, hashes)
	}
	expected := physicalPackageTable(t, source, hashes)
	var absent []string
	for key := range index.Packages {
		if !fs.ValidPath(key) || !strings.HasPrefix(key, "node_modules/") || strings.ContainsAny(key, "\\:\x00") {
			t.Fatalf("unsafe installed index path %q", key)
		}
		if _, ok := expected[key]; !ok {
			absent = append(absent, key)
			hashes[path.Join(key, manifestName)] = "absent"
		}
	}
	unindexed := 0
	for key := range expected {
		if _, ok := index.Packages[key]; !ok {
			unindexed++
		}
	}
	t.Logf("installer index corroboration: records=%d absent=%d unindexed physical positions=%d", len(index.Packages), len(absent), unindexed)
	slices.Sort(absent)
	return hashes, expected, absent
}

// This oracle collects raw files only: no requirement solving, nearest-owner
// lookup, scope propagation or graph construction is duplicated from the parser.
// The real sample uses regular directories; native link behavior has separate
// tests. Refuse linked oracle inputs rather than silently weakening containment.
func physicalPackageTable(t *testing.T, source fs.FS, hashes map[string]string) map[string]string {
	t.Helper()
	expected := map[string]string{}
	queue := []string{modulesName}
	entries := 0
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		children, err := fs.ReadDir(source, dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var packages []string
		for _, child := range children {
			entries++
			if entries > DefaultMaxEntries {
				t.Fatal("physical oracle input limit")
			}
			if strings.HasPrefix(child.Name(), ".") {
				continue
			}
			if child.Type()&fs.ModeSymlink != 0 {
				t.Fatal("physical oracle requires regular package directories")
			}
			if !child.IsDir() {
				continue
			}
			key := path.Join(dir, child.Name())
			if strings.HasPrefix(child.Name(), "@") {
				scoped, e := fs.ReadDir(source, key)
				if e != nil {
					t.Fatal(e)
				}
				for _, p := range scoped {
					entries++
					if entries > DefaultMaxEntries {
						t.Fatal("physical oracle input limit")
					}
					if p.Type()&fs.ModeSymlink != 0 {
						t.Fatal("physical oracle requires regular package directories")
					}
					if p.IsDir() {
						packages = append(packages, path.Join(key, p.Name()))
					}
				}
			} else {
				packages = append(packages, key)
			}
		}
		for _, key := range packages {
			data := snapshotBytes(t, source, path.Join(key, manifestName), hashes)
			var m struct{ Name, Version string }
			if err := json.Unmarshal(data, &m); err != nil {
				t.Fatal(err)
			}
			if m.Name == "" || m.Version == "" {
				t.Fatalf("installed identity unavailable at %s", key)
			}
			namespace, name := "", m.Name
			if parts := strings.SplitN(m.Name, "/", 2); len(parts) == 2 {
				namespace, name = parts[0], parts[1]
			}
			expected[key] = packageurl.NewPackageURL(packageurl.TypeNPM, namespace, name, m.Version, nil, "").ToString()
			queue = append(queue, path.Join(key, modulesName))
		}
	}
	return expected
}

func TestInstalledSnapshotOracleRejectsStaleIndexAuthority(t *testing.T) {
	source := snapshotOf(map[string]string{
		manifestName: childManifest, lockName: independentLock,
		"node_modules/.package-lock.json":            `{"packages":{"node_modules/a":{},"node_modules/missing":{}}}`,
		"node_modules/a/package.json":                installedA,
		"node_modules/a/examples/package.json":       `{"name":"not-installed","version":"1.0.0"}`,
		"node_modules/a/node_modules/b/package.json": `{"name":"b","version":"2.0.0"}`,
		"node_modules/@scope/c/package.json":         `{"name":"@scope/c","version":"3.0.0"}`,
	})
	_, expected, absent := installedSnapshotFacts(t, source)
	if len(expected) != 3 || !reflect.DeepEqual(absent, []string{"node_modules/missing"}) || expected["node_modules/a/examples"] != "" {
		t.Fatal("physical/index facts conflated")
	}
}

func checkInstalledIndex(t *testing.T, r inventory.Result, expected map[string]string, absent []string) {
	t.Helper()
	components := map[string]inventory.Component{}
	for _, c := range r.Document.Components {
		components[c.ID] = c
	}
	seen := map[string]bool{}
	for _, n := range r.Document.Nodes {
		key := n.Context["npm_install_path"]
		if !strings.HasPrefix(key, "node_modules/") {
			continue
		}
		if slices.Contains(absent, key) {
			t.Fatalf("fabricated absent installation %s", key)
		}
		c := components[n.ComponentID]
		if c.PURL != expected[key] || c.VersionSource != "installed_manifest" {
			t.Fatalf("physical identity mismatch at %s: %s != %s", key, c.PURL, expected[key])
		}
		seen[key] = true
	}
	if len(seen) != len(expected) {
		t.Fatalf("observed positions=%d, expected physical index positions=%d", len(seen), len(expected))
	}
}

func snapshotBytes(t *testing.T, source fs.FS, name string, hashes map[string]string) []byte {
	t.Helper()
	data, err := fs.ReadFile(source, name)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(data)
	hashes[name] = hex.EncodeToString(h[:])
	return data
}

type withoutRootLocks struct{ fs.ReadLinkFS }

func (f withoutRootLocks) Open(name string) (fs.File, error) {
	if isLock(name) {
		return nil, fs.ErrNotExist
	}
	file, err := f.ReadLinkFS.Open(name)
	if err == nil && name == "." {
		dir, ok := file.(fs.ReadDirFile)
		if !ok {
			return nil, errors.Join(fs.ErrInvalid, file.Close())
		}
		return &filteredRoot{dir}, nil
	}
	return file, err
}

type filteredRoot struct{ fs.ReadDirFile }

func (f *filteredRoot) ReadDir(n int) ([]fs.DirEntry, error) {
	if n < 1 {
		return nil, fs.ErrInvalid
	}
	var out []fs.DirEntry
	for len(out) < n {
		batch, err := f.ReadDirFile.ReadDir(n - len(out))
		for _, e := range batch {
			if !isLock(e.Name()) {
				out = append(out, e)
			}
		}
		if err != nil {
			return out, err
		}
		if len(batch) == 0 {
			return out, io.ErrNoProgress
		}
	}
	return out, nil
}
