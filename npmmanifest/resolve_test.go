package npmmanifest_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmmanifest"
	"github.com/winezer0/scago/sbom"
)

func resolve(t *testing.T, raw string) inventory.Result {
	t.Helper()
	r, err := npmmanifest.Resolve(context.Background(), fstest.MapFS{"package.json": {Data: []byte(raw)}}, npmmanifest.Options{Path: "package.json"})
	if err != nil {
		t.Fatal(err)
	}
	return roundTrip(t, r)
}

func roundTrip(t *testing.T, r inventory.Result) inventory.Result {
	t.Helper()
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var out inventory.Result
	if err = json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if err = out.Validate(); err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(r)
	b, _ := json.Marshal(out)
	if string(a) != string(b) {
		t.Fatal("result JSON changed audit facts")
	}
	return out
}

func TestDeclarationsScopesAndNoSelectedVersions(t *testing.T) {
	raw := `{"name":"app","version":"1.0.0","dependencies":{"a":"1.2.3","alias":"npm:@s/real@^2","same":"^1","remote":"https://example.invalid/a.tgz"},"devDependencies":{"dev":"~2","same":"^2"},"optionalDependencies":{"same":"^3"},"peerDependencies":{"peer":"^1","optpeer":"^2"},"peerDependenciesMeta":{"optpeer":{"optional":true}},"overrides":{"a":"9.0.0"}}`
	r := resolve(t, raw)
	before, _ := json.Marshal(r)
	if r.Status != inventory.StatusPartial || len(r.Document.Declarations) != 9 || len(r.Document.Relations) != 0 || len(r.Document.Components) != 0 || len(r.Document.ProjectComponents) != 1 {
		t.Fatal("declarations manufactured installations", r.Status, len(r.Document.Declarations))
	}
	if len(inventory.ForMatching(r.Document).Components) != 0 {
		t.Fatal("manifest requirements became selected candidates")
	}
	shadowed := 0
	optional := 0
	alias := false
	for _, d := range r.Document.Declarations {
		if d.Optional != nil && *d.Optional {
			optional++
		}
		if d.Reason == inventory.ReasonNPMOptionalPrecedence {
			shadowed++
		}
		if d.Context["npm_declared_name"] == "alias" {
			alias = d.SubjectPURL == "pkg:npm/%40s/real" && d.Version == "npm:@s/real@^2"
		}
		if d.Evidence[0].Kind != inventory.EvidenceManifest {
			t.Fatal("incorrect evidence")
		}
	}
	if shadowed != 2 || optional != 2 || !alias || len(r.Document.Decisions) != 1 || r.Document.Decisions[0].Effective != "" {
		t.Fatal("lost precedence/alias/peer/override observations", shadowed, optional, alias)
	}
	for mask := range 8 {
		view, err := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
		if err != nil {
			t.Fatal(err)
		}
		view = roundTrip(t, view)
		want := 9
		if mask&1 != 0 {
			want = 7
		}
		if len(view.Document.Declarations) != want || view.Status != inventory.StatusPartial {
			t.Fatal("scope lost root declarations", mask, len(view.Document.Declarations))
		}
		for _, d := range view.AllDiagnostics() {
			for _, o := range d.Occurrences {
				if mask&1 != 0 && o.Scope == inventory.ScopeDevelopment {
					t.Fatal("excluded development diagnostic retained")
				}
			}
		}
		data, err := sbom.MarshalCycloneDXResult(view)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := sbom.Parse(data, sbom.FormatCycloneDXJSON, "manifest.cdx.json", 0, 0)
		if err != nil && !errors.Is(err, sbom.ErrNoScannableComponent) {
			t.Fatal(err)
		}
		gap := false
		for _, d := range parsed.Document.Diagnostics {
			gap = gap || d.Incomplete()
		}
		if !gap {
			t.Fatal("standard export concealed producer partial")
		}
	}
	origin := r.Origin
	origin.RunID = "manifest-acceptance"
	bound, err := r.WithOrigin(origin)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, bound)
	again := resolve(t, raw)
	if !reflect.DeepEqual(r, again) {
		t.Fatal("nondeterministic result")
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("projection mutated original")
	}
}

func TestEmptyUnknownAndDevelopmentCoverage(t *testing.T) {
	for _, tc := range []struct{ name, raw, status, production string }{
		{"empty", `{}`, inventory.StatusComplete, inventory.StatusComplete},
		{"project", `{"name":"@s/app","version":"1.0.0"}`, inventory.StatusComplete, inventory.StatusComplete},
		{"development", `{"devDependencies":{"d":"1.0.0"}}`, inventory.StatusPartial, inventory.StatusComplete},
		{"optional", `{"optionalDependencies":{"a":"*"}}`, inventory.StatusPartial, inventory.StatusPartial},
		{"workspaces", `{"workspaces":["packages/*"]}`, inventory.StatusPartial, inventory.StatusPartial},
		{"bundle", `{"bundledDependencies":["a"]}`, inventory.StatusPartial, inventory.StatusPartial},
		{"empty-workspace", `{"workspaces":[]}`, inventory.StatusComplete, inventory.StatusComplete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := resolve(t, tc.raw)
			view, err := r.ForScope(inventory.Scope{ExcludeDev: true})
			if err != nil || r.Status != tc.status || view.Status != tc.production {
				t.Fatal(r.Status, view.Status, err)
			}
			roundTrip(t, view)
		})
	}
}

type recordingFS struct {
	fs.FS
	opened []string
}

func (f *recordingFS) Open(name string) (fs.File, error) {
	f.opened = append(f.opened, name)
	return f.FS.Open(name)
}

func TestReadBoundaryBudgetAndInvalidInputs(t *testing.T) {
	files := fstest.MapFS{"p/package.json": {Data: []byte(`{"dependencies":{"a":"1","b":"2","c":"3"}}`)}, "p/.npmrc": {Data: []byte("do not read")}, "p/package-lock.json": {Data: []byte("do not read")}, "p/node_modules/a/package.json": {Data: []byte("do not read")}}
	f := &recordingFS{FS: files}
	r, err := npmmanifest.Resolve(context.Background(), f, npmmanifest.Options{Path: "p/package.json", MaxDeclarations: 1})
	if !errors.Is(err, npmmanifest.ErrLimit) || r.Status != inventory.StatusPartial || len(r.Document.Declarations) != 1 || !reflect.DeepEqual(f.opened, []string{"p/package.json"}) {
		t.Fatal("explicit/bounded read failed", err, f.opened)
	}
	roundTrip(t, r)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.opened = nil
	_, err = npmmanifest.Resolve(ctx, f, npmmanifest.Options{Path: "p/package.json"})
	if !errors.Is(err, context.Canceled) || len(f.opened) != 0 {
		t.Fatal("cancelled read executed", err)
	}
	for _, raw := range []string{`null`, `[]`, `{`, `{"dependencies":{"a":1}}`, `{"dependencies":{"a":"1","a":"2"}}`, strings.Repeat("[", 66) + strings.Repeat("]", 66)} {
		r, err = npmmanifest.Resolve(context.Background(), fstest.MapFS{"package.json": {Data: []byte(raw)}}, npmmanifest.Options{Path: "package.json"})
		if err == nil || r.Status != inventory.StatusFailed {
			t.Fatal("invalid input accepted", raw, err, r.Status)
		}
	}
	for _, opt := range []npmmanifest.Options{{Path: "../outside"}, {Path: "."}, {Path: "p/package.json", MaxBytes: 1}, {Path: "p/package.json", MaxDeclarations: -1}, {Path: "p/package.json", MaxBytes: npmmanifest.DefaultMaxBytes + 1}} {
		if _, err = npmmanifest.Resolve(context.Background(), files, opt); err == nil {
			t.Fatal("invalid options accepted", opt)
		}
	}
	if _, err = npmmanifest.Resolve(nil, nil, npmmanifest.Options{Path: "package.json"}); err == nil {
		t.Fatal("nil snapshot accepted")
	}
	r = resolve(t, `{"dependencies":{"bad/name":"^1","alias":"npm:bad/name@^2","source":"file:../outside"}}`)
	if len(r.Document.Declarations) != 3 || r.Status != inventory.StatusPartial {
		t.Fatal("unknown declarations lost")
	}
}

func TestExternalManifestSnapshot(t *testing.T) {
	dir := os.Getenv("SCAGO_NPM_PROJECT_ROOT")
	if dir == "" {
		t.Skip("set SCAGO_NPM_PROJECT_ROOT to an explicit stable snapshot")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	r, err := npmmanifest.Resolve(context.Background(), root.FS(), npmmanifest.Options{Path: "package.json"})
	if err != nil {
		t.Fatal(err)
	}
	r = roundTrip(t, r)
	data, err := fs.ReadFile(root.FS(), "package.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err = json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	observed := map[[3]string]bool{}
	for _, d := range r.Document.Declarations {
		observed[[3]string{d.DeclaredScope, d.Context["npm_declared_name"], d.Version}] = true
	}
	count := 0
	for _, kind := range []string{"dependencies", "devDependencies", "optionalDependencies", "peerDependencies"} {
		if len(raw[kind]) == 0 {
			continue
		}
		var items map[string]string
		if err = json.Unmarshal(raw[kind], &items); err != nil {
			t.Fatal(err)
		}
		for name, value := range items {
			count++
			if !observed[[3]string{kind, name, value}] {
				t.Fatal("original declaration lost", kind, name)
			}
		}
	}
	if len(r.Document.Declarations) != count || len(r.Document.Components) != 0 || len(r.Document.Relations) != 0 {
		t.Fatal("manifest fabricated selected graph")
	}
	for mask := range 8 {
		v, err := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
		if err != nil {
			t.Fatal(err)
		}
		roundTrip(t, v)
	}
	t.Logf("original declarations=%d status=%s selected dependency nodes=%d", count, r.Status, len(r.Document.Components))
}
