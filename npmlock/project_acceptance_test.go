package npmlock_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
	"github.com/winezer0/scago/sbom"
)

func TestProjectSnapshotFixtures(t *testing.T) {
	for _, version := range []int{2, 3} {
		for _, tc := range []struct{ name, full, direct string }{
			{"lock-graph", inventory.StatusComplete, inventory.StatusComplete},
			{"retention", inventory.StatusComplete, inventory.StatusComplete},
			{"direct-missing", inventory.StatusPartial, inventory.StatusComplete},
			{"direct-range", inventory.StatusPartial, inventory.StatusComplete},
			{"shadowed-manifest", inventory.StatusPartial, inventory.StatusPartial},
			{"requirement-checks", inventory.StatusPartial, inventory.StatusPartial},
		} {
			t.Run(fmt.Sprintf("%d/%s", version, tc.name), func(t *testing.T) {
				full := verifySnapshot(t, projectFixture(t, tc.name, version), "package-lock.json")
				direct, err := full.ForScope(inventory.Scope{DirectOnly: true})
				if err != nil || full.Status != tc.full || direct.Status != tc.direct {
					t.Fatalf("err=%v full=%s direct=%s", err, full.Status, direct.Status)
				}
			})
		}
	}
}

// External snapshots are opt-in, read-only inputs. Never clone, install, or save
// their manifests/results to the public repository. The regular suite also runs
// this same acceptance logic against the versioned synthetic fixtures above.
func TestProjectSnapshotAcceptance(t *testing.T) {
	directory := os.Getenv("SCAGO_NPM_PROJECT_ROOT")
	if directory == "" {
		t.Skip("set SCAGO_NPM_PROJECT_ROOT to an explicit stable snapshot")
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	entry := os.Getenv("SCAGO_NPM_PROJECT_LOCK")
	if entry == "" {
		entry = "package-lock.json"
	}
	result := verifySnapshot(t, root.FS(), entry)
	reasons := map[string]int{}
	for _, d := range result.AllDiagnostics() {
		if reason := d.Context["npm_requirement_check"]; reason != "" {
			reasons[reason]++
		}
	}
	t.Logf("requirement checks: %v", reasons)
	codes := map[string]int{}
	for _, d := range result.AllDiagnostics() {
		codes[d.Code]++
	}
	t.Logf("diagnostic groups: %v", codes)
	data, err := fs.ReadFile(root.FS(), entry)
	if err != nil {
		t.Fatal(err)
	}
	var header struct {
		LockfileVersion int `json:"lockfileVersion"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		t.Fatal(err)
	}
	if header.LockfileVersion == 1 {
		verifyLegacyExternalSnapshot(t, root.FS(), entry, result)
	}
}

func verifySnapshot(t *testing.T, sources fs.FS, entry string) inventory.Result {
	t.Helper()
	full, err := npmlock.Resolve(context.Background(), sources, npmlock.Options{Path: entry})
	if err != nil {
		t.Fatal(err)
	}
	full = roundTrip(t, full)
	repeated, err := npmlock.Resolve(context.Background(), sources, npmlock.Options{Path: entry})
	if err != nil || !reflect.DeepEqual(full, repeated) {
		t.Fatal("snapshot changed or result is nondeterministic", err)
	}
	limited, limitErr := npmlock.Resolve(context.Background(), sources, npmlock.Options{Path: entry, MaxRelations: 1})
	if limitErr != nil && !errors.Is(limitErr, npmlock.ErrLimit) {
		t.Fatal(limitErr)
	}
	limited = roundTrip(t, limited)
	if len(limited.Document.Relations) > 1 || len(full.Document.Relations) > 1 && !errors.Is(limitErr, npmlock.ErrLimit) {
		t.Fatal("relationship budget was not enforced")
	}
	if !reflect.DeepEqual(snapshotCandidates(full), snapshotCandidates(limited)) {
		t.Fatal("budget lost matching identities")
	}
	if !reflect.DeepEqual(snapshotPaths(full), snapshotPaths(limited)) {
		t.Fatal("budget lost known installation roles")
	}
	if !reflect.DeepEqual(snapshotDeclarations(full), snapshotDeclarations(limited)) {
		t.Fatal("budget lost original declaration facts")
	}
	for index, r := range []inventory.Result{full, limited} {
		before, _ := json.Marshal(r)
		for mask := range 8 {
			view, err := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
			if err != nil {
				t.Fatal(err)
			}
			roundTrip(t, view)
			verifyStandardProjection(t, view)
			if index == 1 && errors.Is(limitErr, npmlock.ErrLimit) && view.Status != inventory.StatusPartial {
				t.Fatal("scope concealed execution limit")
			}
			again, err := view.ForScope(inventory.Scope{})
			if err != nil || !reflect.DeepEqual(view, again) {
				t.Fatal("projection changed its established audit scope", err)
			}
		}
		origin := r.Origin
		origin.RunID = "snapshot-acceptance"
		bound, err := r.WithOrigin(origin)
		if err != nil {
			t.Fatal(err)
		}
		roundTrip(t, bound)
		view, err := bound.ForScope(inventory.Scope{ExcludeDev: true, DirectOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		roundTrip(t, view)
		after, _ := json.Marshal(r)
		if string(before) != string(after) {
			t.Fatal("projection mutated the input result")
		}
	}
	direct, err := full.ForScope(inventory.Scope{DirectOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("full: %s, candidates=%d nodes=%d relations=%d; limit: %s candidates=%d relations=%d; direct: %s candidates=%d relations=%d", full.Status, len(snapshotCandidates(full)), len(full.Document.Nodes), len(full.Document.Relations), limited.Status, len(snapshotCandidates(limited)), len(limited.Document.Relations), direct.Status, len(snapshotCandidates(direct)), len(direct.Document.Relations))
	return full
}

// Standard SBOMs preserve dependency candidates and a producer coverage summary,
// not the complete declaration/decision audit record. Result JSON remains the
// authoritative evidence and is checked separately above.
func verifyStandardProjection(t *testing.T, result inventory.Result) {
	t.Helper()
	data, err := sbom.MarshalCycloneDXResult(result)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sbom.Parse(data, sbom.FormatCycloneDXJSON, "snapshot.cdx.json", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	purls := func(document inventory.Document) map[string]bool {
		values := map[string]bool{}
		for _, c := range inventory.ForMatching(document).Components {
			values[c.PURL] = true
		}
		return values
	}
	if !reflect.DeepEqual(purls(result.Document), purls(parsed.Document)) {
		t.Fatal("standard export changed matching identities")
	}
	if result.Status == inventory.StatusPartial {
		incomplete := false
		for _, d := range parsed.Document.Diagnostics {
			incomplete = incomplete || d.Incomplete()
		}
		if !incomplete {
			t.Fatal("standard export concealed producer partial status")
		}
	}
}

func snapshotCandidates(r inventory.Result) map[string]bool {
	values := map[string]bool{}
	for _, c := range inventory.ForMatching(r.Document).Components {
		values[c.ID] = true
	}
	return values
}

func snapshotPaths(r inventory.Result) map[string]bool {
	values := map[string]bool{}
	for _, n := range r.Document.Nodes {
		values[fmt.Sprint(n.Project)+":"+n.Context["npm_install_path"]+":"+n.Context["npm_lock_record"]] = true
	}
	return values
}

func snapshotDeclarations(r inventory.Result) map[string]bool {
	values := map[string]bool{}
	declarations := append([]inventory.Declaration(nil), r.Document.Declarations...)
	for _, components := range [][]inventory.Component{r.Document.Components, r.Document.ProjectComponents} {
		for _, c := range components {
			declarations = append(declarations, c.Declarations...)
		}
	}
	for _, d := range declarations {
		// Compare observed syntax, not how many runtime/development paths were
		// expanded before the limit. Neither owner IDs nor selected PURLs can
		// stand for the unexpanded requirement's original package identity.
		for _, e := range d.Evidence {
			location := ""
			if e.Location != nil {
				location = e.Location.Path
			}
			key, _ := json.Marshal([]any{d.Version, d.DeclaredScope, d.Optional, e.Kind, e.OriginalName, e.NodeID, location})
			values[string(key)] = true
		}
	}
	return values
}
