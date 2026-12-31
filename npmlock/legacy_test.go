package npmlock_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

func TestLegacySnapshotAndEquivalentInstallation(t *testing.T) {
	files := projectFixture(t, "legacy", 3)
	legacy := verifySnapshot(t, files, "package-lock-v1.json")
	auditLegacyFacts(t, files, "package-lock-v1.json", legacy)
	modern := verifySnapshot(t, files, "package-lock.json")
	identities := func(r inventory.Result) map[string]bool {
		out := map[string]bool{}
		for _, c := range inventory.ForMatching(r.Document).Components {
			out[c.PURL] = true
		}
		return out
	}
	edges := func(r inventory.Result) map[string]bool {
		nodes := map[string]string{}
		for _, n := range r.Document.Nodes {
			nodes[n.ID] = fmt.Sprint(n.Project) + ":" + n.Context["npm_install_path"] + ":" + n.Context["npm_scope"]
		}
		out := map[string]bool{}
		for _, e := range r.Document.Relations {
			out[nodes[e.From]+"->"+nodes[e.To]] = true
		}
		return out
	}
	if legacy.Status != inventory.StatusPartial || modern.Status != inventory.StatusComplete || !reflect.DeepEqual(identities(legacy), identities(modern)) || !reflect.DeepEqual(edges(legacy), edges(modern)) {
		t.Fatal("equivalent installations changed identities or ancestor resolution", legacy.Status, modern.Status)
	}
	for _, c := range legacy.Document.Components {
		for _, d := range c.Declarations {
			for _, e := range d.Evidence {
				if e.Kind == inventory.EvidenceLockfile && d.Optional != nil {
					t.Fatal("v1 requires invented optional classification")
				}
			}
		}
	}
}

func TestLegacyLockOnlyHasNoFabricatedRootEdges(t *testing.T) {
	files := projectFixture(t, "legacy", 3)
	delete(files, "package.json")
	r := verifySnapshot(t, files, "package-lock-v1.json")
	if r.Status != inventory.StatusPartial || len(inventory.ForMatching(r.Document).Components) != 5 {
		t.Fatal(r.Status)
	}
	projects := map[string]bool{}
	for _, n := range r.Document.Nodes {
		if n.Project {
			projects[n.ID] = true
		}
	}
	for _, e := range r.Document.Relations {
		if projects[e.From] {
			t.Fatal("hoisted install treated as direct root dependency")
		}
	}
	for _, n := range r.Document.Nodes {
		if !n.Project && (n.Directness != inventory.DirectnessUnknown || n.Context["npm_scope"] != "") {
			t.Fatalf("unknown root path inferred: %+v", n)
		}
	}
}

func TestLegacyInputLimitsAndManifestFailure(t *testing.T) {
	for _, raw := range []string{`{"lockfileVersion":1,"dependencies":[]}`, `{"lockfileVersion":1,"dependencies":null}`, `{"lockfileVersion":1,"dependencies":null,"packages":{"":{},"node_modules/injected":{"version":"1.0.0"}}}`} {
		_, err := npmlock.Resolve(context.Background(), fstest.MapFS{"package-lock.json": {Data: []byte(raw)}}, npmlock.Options{Path: "package-lock.json"})
		if err == nil {
			t.Fatal("invalid installation table accepted")
		}
	}
	files := projectFixture(t, "legacy", 3)
	files["package.json"] = &fstest.MapFile{Data: []byte(`{`)}
	r, err := npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock-v1.json"})
	if err == nil || r.Status != inventory.StatusPartial || len(inventory.ForMatching(r.Document).Components) != 5 {
		t.Fatal("bad manifest lost known locks", err, r.Status)
	}
	if err = r.Validate(); err != nil {
		t.Fatal(err)
	}
	r, err = npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock-v1.json", MaxPackages: 2})
	if !errors.Is(err, npmlock.ErrLimit) || len(r.Document.Components) == 0 {
		t.Fatal("bounded legacy facts lost", err)
	}
}

func TestLegacyAliasScopedIdentityAndExplicitReads(t *testing.T) {
	files := fstest.MapFS{
		"project/package-lock.json": {Data: []byte(`{"lockfileVersion":1,"name":"app","version":"1.0.0","dependencies":{"alias":{"version":"npm:@s/real@2.0.0"},"@s/pkg":{"version":"1.0.0","requires":{"alias":"npm:@s/real@^2"}},"broken":null}}`)},
		"project/package.json":      {Data: []byte(`{"name":"app","version":"1.0.0","dependencies":{"alias":"npm:@s/real@^2","@s/pkg":"^1"}}`)},
		"project/.npmrc":            {Data: []byte("must not be read")},
	}
	observed := &observedFS{FS: files}
	r, err := npmlock.Resolve(context.Background(), observed, npmlock.Options{Path: "project/package-lock.json"})
	if err != nil {
		t.Fatal(err)
	}
	r = roundTrip(t, r)
	if r.Status != inventory.StatusPartial || len(named(r, "real")) != 1 || len(named(r, "pkg")) != 1 || !reflect.DeepEqual(observed.opened, []string{"project/package-lock.json", "project/package.json"}) {
		t.Fatal("identity or source boundary", observed.opened)
	}
}

func TestLegacyEquivalentV2AndManifestDrift(t *testing.T) {
	files := projectFixture(t, "legacy", 2)
	verifySnapshot(t, files, "package-lock.json")
	var manifest map[string]any
	if err := json.Unmarshal(files["package.json"].Data, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["dependencies"] = map[string]string{"a": "^9", "missing": "^1"}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	files["package.json"] = &fstest.MapFile{Data: data}
	r, err := npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock-v1.json"})
	if err != nil || named(r, "a")[0].Version != "1.0.0" || r.Status != inventory.StatusPartial {
		t.Fatal("manifest replaced selected lock identity", err)
	}
	missing, mismatch := false, false
	for _, d := range r.AllDiagnostics() {
		missing = missing || d.Code == "npm_lock_dependency_missing"
		mismatch = mismatch || d.Context["npm_requirement_check"] == "version_mismatch"
	}
	if !missing || !mismatch {
		t.Fatal("manifest requirements not checked against installations")
	}
	roundTrip(t, r)
}
