package npmworkspace

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func TestDiscoveryLimitsKeepAdmittedProjects(t *testing.T) {
	for _, tc := range []struct {
		name        string
		options     Options
		source      fstest.MapFS
		minProjects int
	}{
		{"inputs", Options{Root: ".", MaxInputs: 1}, snapshotOf(map[string]string{"a/package-lock.json": independentLock, "b/package-lock.json": independentLock}), 1},
		{"entries", Options{Root: ".", MaxEntries: 3}, snapshotOf(map[string]string{"package-lock.json": independentLock, "z.txt": "outside count", "zz.txt": "outside count", "zzz.txt": "outside count"}), 1},
		{"depth", Options{Root: ".", MaxDepth: 1}, snapshotOf(map[string]string{"a/package-lock.json": independentLock, "deep/nested/package.json": childManifest}), 1},
		{"bytes", Options{Root: ".", MaxBytes: len(independentLock)}, snapshotOf(map[string]string{"a/package-lock.json": independentLock, "b/package-lock.json": independentLock}), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := verified(t, tc.source, tc.options)
			if !errors.Is(err, ErrLimit) || r.Status == inventory.StatusComplete || len(r.Document.Analysis.Projects) < tc.minProjects {
				t.Fatalf("%s %v %+v", r.Status, err, r.Document.Analysis)
			}
			if tc.name != "bytes" && r.Document.Analysis.DiscoveryComplete {
				t.Fatal("limit was hidden")
			}
			if tc.minProjects > 0 && len(inventory.ForMatching(r.Document).Components) != 1 {
				t.Fatal("known project lost")
			}
		})
	}
}

func TestSymlinksNeverRead(t *testing.T) {
	source := snapshotOf(map[string]string{"good/package-lock.json": independentLock, "link/package.json": childManifest})
	source["directory-link"] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("outside")}
	source["link/package.json"].Mode = fs.ModeSymlink
	r, err := verified(t, source, Options{Root: "."})
	if !errors.Is(err, ErrInput) || r.Status != inventory.StatusPartial || len(r.Document.Analysis.Inputs) != 1 || len(inventory.ForMatching(r.Document).Components) != 1 {
		t.Fatalf("%s %v %+v", r.Status, err, r.Document.Analysis)
	}
	for _, root := range []string{"directory-link", "link/package.json"} {
		r, err = Resolve(context.Background(), source, Options{Root: root})
		if err == nil || r.Status != inventory.StatusFailed {
			t.Fatalf("followed symlink root %s", root)
		}
	}
}

type faultFS struct {
	fs.FS
	failOpen, failClose, failRead string
}

func (f faultFS) Open(name string) (fs.File, error) {
	if name == f.failOpen {
		return nil, fs.ErrPermission
	}
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}
	if name == f.failClose || name == f.failRead {
		return &faultFile{File: file, close: name == f.failClose, read: name == f.failRead}, nil
	}
	return file, nil
}

type faultFile struct {
	fs.File
	close, read bool
}

func (f *faultFile) Read(p []byte) (int, error) {
	if f.read {
		return 0, io.ErrUnexpectedEOF
	}
	return f.File.Read(p)
}
func (f *faultFile) Close() error {
	err := f.File.Close()
	if f.close {
		return errors.Join(err, io.ErrClosedPipe)
	}
	return err
}
func (f *faultFile) ReadDir(n int) ([]fs.DirEntry, error) { return f.File.(fs.ReadDirFile).ReadDir(n) }

func TestReadAndCloseFailuresAreVisible(t *testing.T) {
	source := snapshotOf(map[string]string{"a/package-lock.json": independentLock, "b/package-lock.json": independentLock})
	for _, tc := range []struct {
		name   string
		source fs.FS
	}{
		{"unreadable_directory", faultFS{FS: source, failOpen: "b"}},
		{"close_directory", faultFS{FS: source, failClose: "b"}},
		{"read_file", faultFS{FS: source, failRead: "b/package-lock.json"}},
		{"close_file", faultFS{FS: source, failClose: "b/package-lock.json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := verified(t, tc.source, Options{Root: "."})
			if err == nil || r.Status != inventory.StatusPartial || len(inventory.ForMatching(r.Document).Components) != 1 {
				t.Fatalf("%s %v", r.Status, err)
			}
		})
	}
}

func TestWorkspacePatternsConservative(t *testing.T) {
	for _, tc := range []struct {
		pattern, dir string
		valid, match bool
	}{
		{"packages/*", "packages/a", true, true}, {"packages/*", "packages/a/b", true, false},
		{"packages/**", "packages/a/b", true, true}, {"**/pkg?", "packages/pkg1", true, true},
		{"**/**/pkg[12]", "pkg2", true, true}, {"packages/[ab]", "packages/c", true, false},
		{"../outside", "outside", false, false}, {"!packages/a", "packages/a", false, false},
		{"{a,b}/*", "a/x", false, false}, {"packages/[", "packages/a", false, false},
		{"packages/**x", "packages/axx", false, false}, {"/absolute", "absolute", false, false},
		{"a\\b", "a/b", false, false}, {"a//b", "a/b", false, false},
	} {
		t.Run(tc.pattern, func(t *testing.T) {
			if validPattern(tc.pattern) != tc.valid {
				t.Fatal("validation")
			}
			if tc.valid && glob(tc.pattern, tc.dir) != tc.match {
				t.Fatal("matching")
			}
		})
	}
	for _, workspace := range []string{`["packages/*","packages/**"]`, `{"packages":["packages/*"]}`} {
		source := snapshotOf(map[string]string{"package.json": `{"workspaces":` + workspace + `}`, "packages/a/package.json": `{"name":"a"}`})
		r, err := verified(t, source, Options{Root: "."})
		if err != nil || r.Status != inventory.StatusComplete || len(inputByPath(t, r, "packages/a/package.json").Owners) != 1 {
			t.Fatalf("%s %v", r.Status, err)
		}
	}
	for _, workspace := range []string{`["missing/*"]`, `["{a,b}/*"]`, `"packages/*"`, `{"packages":null}`, `{"packages":["packages/*"],"nohoist":["**"]}`} {
		r, err := verified(t, snapshotOf(map[string]string{"package.json": `{"workspaces":` + workspace + `}`, "packages/a/package.json": `{"name":"a"}`}), Options{Root: "."})
		if err != nil || r.Status != inventory.StatusPartial || len(r.Document.Analysis.Projects) != 2 {
			t.Fatalf("%s %v", r.Status, err)
		}
		found := false
		for _, d := range r.AllDiagnostics() {
			found = found || d.Code == diagnosticWorkspace
		}
		if !found {
			t.Fatal("unsupported workspace hidden")
		}
	}
}

func TestIncompleteDiscoveryDoesNotDischargeManifestGap(t *testing.T) {
	source := snapshotOf(map[string]string{"package.json": `{"workspaces":["packages/*"],"bundledDependencies":["a"]}`, "packages/a/package.json": `{}`, "too/deep/a/package.json": `{}`})
	r, err := verified(t, source, Options{Root: ".", MaxDepth: 2})
	if err == nil || r.Status != inventory.StatusPartial {
		t.Fatal(err)
	}
	found := 0
	for _, d := range r.AllDiagnostics() {
		if d.Code == "npm_manifest_coverage_unverified" {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("workspace/bundled gap lost: %d", found)
	}
}

func TestSnapshotReadWhitelistAndCache(t *testing.T) {
	s := &snapshot{source: snapshotOf(map[string]string{"package.json": `{}`, "node_modules/a/package.json": "secret"}), ctx: context.Background(), allowed: map[string]bool{"package.json": true}, data: map[string][]byte{}, failures: map[string]error{}, remaining: 2}
	for i := 0; i < 2; i++ {
		f, err := s.Open("package.json")
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(f)
		f.Close()
		if string(data) != "{}" {
			t.Fatal(string(data))
		}
	}
	if s.remaining != 0 {
		t.Fatal("read budget was charged twice")
	}
	for _, name := range []string{"../escape", "node_modules/a/package.json", "missing/package.json"} {
		if _, err := s.Open(name); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(name, err)
		}
	}
	info, _ := (&snapshotFile{name: "package.json", Reader: bytes.NewReader([]byte("{}"))}).Stat()
	if info.Name() != "package.json" || info.IsDir() || info.Sys() != nil || !info.ModTime().IsZero() {
		t.Fatal(info)
	}
}

func TestWorkspaceMatchingBudgetRetainsDeclarations(t *testing.T) {
	source := snapshotOf(map[string]string{"package.json": `{"workspaces":["packages/*","tools/*"]}`, "packages/a/package.json": childManifest})
	r, err := verified(t, source, Options{Root: ".", MaxWorkspaceChecks: 1})
	if !errors.Is(err, ErrLimit) || r.Status != inventory.StatusPartial || len(r.Document.Declarations) != 1 || len(r.Document.Analysis.Projects) != 2 {
		t.Fatalf("%s %v", r.Status, err)
	}
	for _, project := range r.Document.Analysis.Projects {
		if project.Entry == manifestName && project.SelectionComplete {
			t.Fatal("workspace budget hidden")
		}
	}
}

func TestActualFilesystemSymlink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, lockName), []byte(independentLock), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, manifestName), []byte(childManifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	confined, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer confined.Close()
	r, err := verified(t, confined.FS(), Options{Root: "."})
	if !errors.Is(err, ErrInput) || r.Status != inventory.StatusPartial || len(r.Document.Analysis.Inputs) != 1 || len(r.Document.Declarations) != 0 {
		t.Fatalf("%s %v %+v", r.Status, err, r.Document.Analysis)
	}
	managed, managedErr := Analyze(context.Background(), root, Options{})
	if !errors.Is(managedErr, ErrInput) || !reflect.DeepEqual(managed, r) {
		t.Fatal("managed source link containment changed", managedErr)
	}
}

func TestFailedReadsConsumeBudget(t *testing.T) {
	s := &snapshot{source: faultFS{FS: snapshotOf(map[string]string{"a/package.json": "{}", "b/package.json": "{}"}), failClose: "a/package.json"}, ctx: context.Background(), allowed: map[string]bool{"a/package.json": true, "b/package.json": true}, data: map[string][]byte{}, failures: map[string]error{}, remaining: 2}
	if _, err := s.Open("a/package.json"); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if _, err := s.Open("b/package.json"); !errors.Is(err, ErrLimit) {
		t.Fatal("failed close bypassed total bytes", err)
	}
}
