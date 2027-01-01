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

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
)

func TestAnalyzeSourceSelection(t *testing.T) {
	lockedManifest := strings.ReplaceAll(strings.ReplaceAll(childManifest, "child", "independent"), "^1.0.0", "^2.0.0")
	for _, tc := range []struct {
		name, status, version string
		files                 map[string]string
		declarations          int
		wantError             bool
	}{
		{"lock_over_installed", inventory.StatusComplete, "2.1.0", map[string]string{manifestName: lockedManifest, lockName: independentLock, "node_modules/a/package.json": installedA}, 0, false},
		{"shrinkwrap_over_lock", inventory.StatusComplete, "2.1.0", map[string]string{manifestName: lockedManifest, shrinkwrapName: independentLock, lockName: "{", "node_modules/a/package.json": installedA}, 0, false},
		{"installed_without_lock", inventory.StatusComplete, "1.3.0", map[string]string{manifestName: childManifest, "node_modules/a/package.json": installedA}, 0, false},
		{"manifest_only", inventory.StatusPartial, "", map[string]string{manifestName: childManifest}, 1, false},
		{"lock_without_manifest", inventory.StatusComplete, "2.1.0", map[string]string{lockName: independentLock}, 0, false},
		{"installed_without_manifest", inventory.StatusPartial, "1.3.0", map[string]string{"node_modules/a/package.json": installedA}, 0, false},
		{"bad_lock_no_fallback", inventory.StatusPartial, "", map[string]string{manifestName: childManifest, lockName: "{", "node_modules/a/package.json": installedA}, 1, true},
		{"bad_shrinkwrap_no_fallback", inventory.StatusPartial, "", map[string]string{manifestName: childManifest, shrinkwrapName: "{", lockName: independentLock}, 1, true},
		{"failed_project_keeps_other", inventory.StatusPartial, "2.1.0", map[string]string{manifestName: childManifest, lockName: "{", "other/package-lock.json": independentLock}, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := nativeAnalysisInput(t, tc.files)
			got, err := Analyze(context.Background(), dir, Options{})
			if (err != nil) != tc.wantError || got.Status != tc.status || len(got.Document.Declarations) != tc.declarations {
				t.Fatalf("status=%s declarations=%d error=%v", got.Status, len(got.Document.Declarations), err)
			}
			components := inventory.ForMatching(got.Document).Components
			if tc.version == "" {
				if len(components) != 0 {
					t.Fatal("declaration or failed input became an observed version")
				}
			} else if len(components) != 1 || components[0].Version != tc.version {
				t.Fatal("wrong selected installation", components)
			}
			if tc.name == "installed_without_lock" && components[0].VersionSource != "installed_manifest" {
				t.Fatal("installed provenance lost")
			}
			root, e := os.OpenRoot(dir)
			if e != nil {
				t.Fatal(e)
			}
			want, resolveErr := verified(t, root.FS(), Options{Root: "."})
			if e = root.Close(); e != nil {
				t.Fatal(e)
			}
			if (resolveErr != nil) != tc.wantError || !reflect.DeepEqual(got, want) {
				t.Fatal("managed and borrowed entry points diverged", resolveErr)
			}
			checkAnalyzeConsumer(t, got)
			for name, data := range tc.files {
				current, e := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
				if e != nil || string(current) != data {
					t.Fatal("source changed", name, e)
				}
			}
		})
	}
}

func TestAnalyzeFixtureAndSubroot(t *testing.T) {
	fixture := filepath.Join("..", "testdata", "npm_projects", "lock-graph")
	baseline, err := Analyze(context.Background(), fixture, Options{})
	if err != nil || baseline.Status != inventory.StatusComplete {
		t.Fatal("repository fixture", baseline.Status, err)
	}
	narrowed, err := Analyze(nil, filepath.Dir(fixture), Options{Root: filepath.Base(fixture)})
	if err != nil {
		t.Fatal(err)
	}
	// Root is discovery provenance; graph facts and matching identities stay local.
	if !reflect.DeepEqual(purls(narrowed), purls(baseline)) || !reflect.DeepEqual(graphFacts(t, narrowed, lockName), graphFacts(t, baseline, lockName)) {
		t.Fatal("explicit subroot changed lock facts")
	}
	checkAnalyzeConsumer(t, narrowed)
	for _, options := range []Options{{MaxBytes: 1}, {MaxEntries: 1}, {MaxInputs: 1}} {
		r, e := Analyze(context.Background(), fixture, options)
		if !errors.Is(e, ErrLimit) || r.Status == inventory.StatusComplete {
			t.Fatal("managed entry ignored limits", options, r.Status, e)
		}
		if e := r.Validate(); e != nil {
			t.Fatal(e)
		}
	}
}

func TestAnalyzeValidation(t *testing.T) {
	dir := nativeAnalysisInput(t, map[string]string{manifestName: childManifest})
	missing := filepath.Join(dir, "missing")
	for _, tc := range []struct {
		name, directory string
		options         Options
		want            error
	}{
		{"empty_directory", "", Options{}, ErrInput},
		{"missing_directory", missing, Options{}, fs.ErrNotExist},
		{"file_is_not_directory", filepath.Join(dir, manifestName), Options{}, ErrInput},
		{"outside_root", dir, Options{Root: "../outside"}, ErrInput},
		{"absolute_root", dir, Options{Root: "/outside"}, ErrInput},
		{"invalid_limit_before_open", missing, Options{MaxBytes: -1}, ErrLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Analyze(context.Background(), tc.directory, tc.options)
			if !errors.Is(err, tc.want) || r.Status != inventory.StatusFailed || r.Validate() != nil {
				t.Fatal(r.Status, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err := Analyze(ctx, missing, Options{})
	if !errors.Is(err, context.Canceled) || errors.Is(err, fs.ErrNotExist) || r.Status != inventory.StatusFailed || r.Validate() != nil {
		t.Fatal("canceled request opened the directory", r.Status, err)
	}
	// The borrowed contract still requires its explicit relative root.
	_, err = Resolve(context.Background(), snapshotOf(map[string]string{manifestName: childManifest}), Options{})
	if !errors.Is(err, ErrInput) {
		t.Fatal("borrowed entry acquired implicit defaults")
	}
}

func TestOwnedRootCleanupPreservesFactsAndErrors(t *testing.T) {
	closeFailure := errors.New("root cleanup failed")
	for _, tc := range []struct {
		name, lock string
		closeError error
		canceled   bool
	}{
		{"success", independentLock, nil, false},
		{"failed_lock", "{", nil, false},
		{"cleanup_with_facts", independentLock, closeFailure, false},
		{"cleanup_and_parse_failure", "{", closeFailure, false},
		{"cleanup_and_cancel", independentLock, closeFailure, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			source := snapshotOf(map[string]string{lockName: tc.lock})
			before, beforeErr := Resolve(ctx, source, Options{Root: "."})
			closed := 0
			got, err := resolveOwnedRoot(ctx, source, Options{Root: "."}, func() error {
				closed++
				return tc.closeError
			})
			if closed != 1 || got.Validate() != nil || !reflect.DeepEqual(purls(got), purls(before)) {
				t.Fatal("cleanup lost facts or ownership", closed, err)
			}
			if tc.closeError == nil {
				if (err != nil) != (beforeErr != nil) || !reflect.DeepEqual(got, before) {
					t.Fatal("successful cleanup changed the result", err)
				}
			} else {
				if !errors.Is(err, tc.closeError) || got.Status == inventory.StatusComplete {
					t.Fatal("cleanup failure concealed", err, got.Status)
				}
				for _, d := range before.AllDiagnostics() {
					found := false
					for _, current := range got.AllDiagnostics() {
						found = found || reflect.DeepEqual(d, current)
					}
					if !found {
						t.Fatal("cleanup erased the original diagnostic", d)
					}
				}
			}
			if tc.canceled && !errors.Is(err, context.Canceled) {
				t.Fatal("cancellation identity lost", err)
			}
			if beforeErr != nil && !strings.Contains(err.Error(), beforeErr.Error()) {
				t.Fatal("parse error lost", err)
			}
		})
	}
}

func nativeAnalysisInput(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func checkAnalyzeConsumer(t *testing.T, result inventory.Result) {
	t.Helper()
	verifyPublished(t, result)
	for mask := 0; mask < 8; mask++ {
		view, err := result.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
		if err != nil || view.Validate() != nil {
			t.Fatal("managed result scope", mask, err)
		}
		if len(purls(view)) > 0 {
			checkSnapshotSBOM(t, view)
			continue
		}
		// Empty/manifest-only results remain auditable as Result JSON, but a
		// standard SBOM must not manufacture a scannable dependency for them.
		data, err := sbom.MarshalCycloneDXResult(view)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := sbom.Parse(data, sbom.FormatCycloneDXJSON, "managed.cdx.json", 0, 0)
		want := sbom.ErrEmpty
		if len(view.Document.Components)+len(view.Document.ProjectComponents) > 0 {
			want = sbom.ErrNoScannableComponent
		}
		if !errors.Is(err, want) || parsed.Scannable != 0 {
			t.Fatal("empty result became a scannable SBOM", parsed.Scannable, err)
		}
	}
}
