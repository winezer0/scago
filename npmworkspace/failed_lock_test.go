package npmworkspace

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

const retainedManifest = `{"name":"app","version":"9.0.0","dependencies":{"a":"1.0.0","alias":"npm:real@^2"},"devDependencies":{"d":"~3"},"optionalDependencies":{"a":"^1"},"peerDependencies":{"p":">=4"}}`

func TestFailedLockRetainsManifestDeclarations(t *testing.T) {
	for _, tc := range []struct{ name, lock, data string }{
		{"syntax", lockName, "!"},
		{"unsupported_version", lockName, `{"lockfileVersion":4,"packages":{"":{}}}`},
		{"missing_importer", lockName, `{"lockfileVersion":3,"packages":{"node_modules/a":{"version":"1.0.0"}}}`},
		{"bad_shrinkwrap", shrinkwrapName, "{"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{manifestName: retainedManifest, tc.lock: tc.data, "node_modules/a/package.json": installedA}
			if tc.lock == shrinkwrapName {
				files[lockName] = independentLock
			}
			source := &retainedInputFS{tracedInstallation: &tracedInstallation{MapFS: snapshotOf(files)}, opens: map[string]int{}}
			r, err := verified(t, source, Options{Root: "."})
			if err == nil || r.Status != inventory.StatusPartial || len(r.Document.Declarations) != 5 || len(purls(r)) != 0 || len(r.Document.Relations) != 0 {
				t.Fatalf("status=%s declarations=%d matching=%v error=%v", r.Status, len(r.Document.Declarations), purls(r), err)
			}
			if tc.name == "syntax" {
				var syntax *json.SyntaxError
				if !errors.As(err, &syntax) {
					t.Fatal("original lock error lost", err)
				}
			}
			assertProjectStatus(t, r, tc.lock, inventory.StatusFailed)
			assertProjectStatus(t, r, manifestName, inventory.StatusPartial)
			if len(r.Document.Analysis.Projects) != 2 || inputByPath(t, r, manifestName).Role != inventory.InputEntry {
				t.Fatal("manifest did not retain its independent entry")
			}
			if source.installReads != 0 || source.opens[manifestName] != 1 || inputByPath(t, r, modulesName).Role != inventory.InputExcluded {
				t.Fatal("retention read installations or bypassed the shared cache", source.opens)
			}
			if tc.lock == shrinkwrapName && (source.opens[lockName] != 0 || inputByPath(t, r, lockName).Role != inventory.InputExcluded) {
				t.Fatal("failed shrinkwrap selected the lower-priority lock")
			}
			seen := map[string]string{}
			for _, d := range r.Document.Declarations {
				seen[d.DeclaredScope+":"+d.Context["npm_declared_name"]] = d.Version
				if d.NodeID == "" || d.Disposition != inventory.DeclarationNotPropagated || len(d.Evidence) == 0 || d.Evidence[0].Location.Path != manifestName {
					t.Fatal("declaration ownership or source lost", d)
				}
			}
			want := map[string]string{"dependencies:a": "1.0.0", "dependencies:alias": "npm:real@^2", "devDependencies:d": "~3", "optionalDependencies:a": "^1", "peerDependencies:p": ">=4"}
			if !reflect.DeepEqual(seen, want) {
				t.Fatal("original declarations changed", seen)
			}
			for mask := 0; mask < 8; mask++ {
				view, e := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
				if e != nil || view.Status != inventory.StatusPartial || len(purls(view)) != 0 {
					t.Fatal("scope hid the lock failure or invented a version", mask, e)
				}
			}
			checkAnalyzeConsumer(t, r)
		})
	}
}

func TestFailedLockRetentionDoesNotRestartInterruptedWork(t *testing.T) {
	for _, stop := range []error{ErrLimit, npmlock.ErrLimit, context.Canceled, context.DeadlineExceeded} {
		t.Run(stop.Error(), func(t *testing.T) {
			source := &retainedInputFS{tracedInstallation: &tracedInstallation{MapFS: snapshotOf(map[string]string{manifestName: childManifest, lockName: "{", "node_modules/a/package.json": installedA})}, opens: map[string]int{}, lockError: stop}
			r, err := verified(t, source, Options{Root: "."})
			if !errors.Is(err, stop) || r.Status != inventory.StatusFailed || len(r.Document.Analysis.Projects) != 1 || len(r.Document.Declarations) != 0 || source.installReads != 0 {
				t.Fatal("interruption triggered declaration retention or installation", r.Status, err)
			}
		})
	}
	// The manifest has been read successfully before the lock exhausts the
	// shared byte budget. Its cached bytes do not authorize a new parse pass.
	source := snapshotOf(map[string]string{manifestName: childManifest, lockName: independentLock})
	r, err := verified(t, source, Options{Root: ".", MaxBytes: len(childManifest) + 2})
	if !errors.Is(err, ErrLimit) || len(r.Document.Analysis.Projects) != 1 || len(r.Document.Declarations) != 0 {
		t.Fatal("shared limit restarted parsing", err)
	}
}

func TestFailedLockUnreadableManifestIsNotAnEntry(t *testing.T) {
	for _, manifest := range []string{"", "{", `{"dependencies":[]}`} {
		files := map[string]string{lockName: "{"}
		if manifest != "" {
			files[manifestName] = manifest
		}
		r, err := verified(t, snapshotOf(files), Options{Root: "."})
		if err == nil || r.Status != inventory.StatusFailed || len(r.Document.Analysis.Projects) != 1 || len(r.Document.Declarations) != 0 {
			t.Fatal("unreadable manifest fabricated facts", r.Status, err)
		}
	}
	r, err := verified(t, faultFS{FS: snapshotOf(map[string]string{lockName: "{", manifestName: childManifest}), failRead: manifestName}, Options{Root: "."})
	if err == nil || r.Status != inventory.StatusFailed || len(r.Document.Analysis.Projects) != 1 || len(r.Document.Declarations) != 0 {
		t.Fatal("failed manifest read was treated as readable", r.Status, err)
	}
	// A known empty manifest is still an observed project, not a repaired lock.
	r, err = verified(t, snapshotOf(map[string]string{lockName: "{", manifestName: `{}`}), Options{Root: "."})
	if err == nil || r.Status != inventory.StatusPartial || len(r.Document.Analysis.Projects) != 2 || len(purls(r)) != 0 {
		t.Fatal("empty manifest concealed the failed lock", r.Status, err)
	}
	assertProjectStatus(t, r, lockName, inventory.StatusFailed)
	assertProjectStatus(t, r, manifestName, inventory.StatusComplete)
}

func TestFailedMemberLockKeepsParentAndIndependentManifest(t *testing.T) {
	source := snapshotOf(map[string]string{
		manifestName: `{"name":"root","version":"1.0.0","workspaces":["packages/*"],"dependencies":{"child":"file:packages/child"}}`,
		lockName:     workspaceLock, "packages/child/package.json": childManifest,
		"packages/child/package-lock.json": "{",
	})
	r, err := verified(t, source, Options{Root: "."})
	if err == nil || r.Status != inventory.StatusPartial || len(r.Document.Analysis.Projects) != 3 || len(r.Document.Declarations) != 1 || len(purls(r)) != 2 {
		t.Fatal("failed member lock changed the parent graph or hid declarations", r.Status, err)
	}
	assertProjectStatus(t, r, lockName, inventory.StatusComplete)
	assertProjectStatus(t, r, "packages/child/package-lock.json", inventory.StatusFailed)
	assertProjectStatus(t, r, "packages/child/package.json", inventory.StatusPartial)
	baseline, parseErr := npmlock.Resolve(context.Background(), source, npmlock.Options{Path: lockName})
	if parseErr != nil || !reflect.DeepEqual(graphFacts(t, r, lockName), graphFacts(t, baseline, lockName)) {
		t.Fatal("retention changed the usable parent lock graph", parseErr)
	}
	input := inputByPath(t, r, "packages/child/package.json")
	if input.Role != inventory.InputEntry || len(input.Selections) != 2 || !reflect.DeepEqual(input.Owners, []string{manifestName}) {
		t.Fatal("parent membership or standalone selection lost", input)
	}
	for _, n := range r.Document.Nodes {
		if n.Context[inventory.ContextEntry] == "packages/child/package.json" && !n.Project {
			t.Fatal("manifest created an installed dependency node")
		}
	}
	checkAnalyzeConsumer(t, r)
}

type retainedInputFS struct {
	*tracedInstallation
	opens     map[string]int
	lockError error
}

func (s *retainedInputFS) Open(name string) (fs.File, error) {
	s.opens[name]++
	if name == lockName && s.lockError != nil {
		return nil, s.lockError
	}
	return s.tracedInstallation.Open(name)
}

func assertProjectStatus(t *testing.T, r inventory.Result, entry, status string) {
	t.Helper()
	for _, project := range r.Document.Analysis.Projects {
		if project.Entry == entry {
			if project.Status != status {
				t.Fatalf("entry=%s status=%s want=%s", entry, project.Status, status)
			}
			return
		}
	}
	t.Fatal("project not published", entry)
}
