package npminstalled_test

import (
	"context"
	"encoding/json"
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

type noLinks struct{ fs.FS }

type snapshot struct{ fstest.MapFS }

func (s snapshot) Lstat(name string) (fs.FileInfo, error) { return s.MapFS.Lstat(name) }
func (s snapshot) ReadLink(name string) (string, error) {
	f := s.MapFS[name]
	if f == nil || f.Mode&fs.ModeSymlink == 0 {
		return "", fs.ErrInvalid
	}
	return string(f.Data), nil
}
func files(values map[string]string) snapshot {
	s := snapshot{fstest.MapFS{}}
	for k, v := range values {
		s.MapFS[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return s
}
func (s snapshot) link(key, target string) {
	s.MapFS[key] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte(target)}
}
func resolve(t *testing.T, s fs.FS, o npminstalled.Options) inventory.Result {
	t.Helper()
	if o.Path == "" {
		o.Path = "package.json"
	}
	r, err := npminstalled.Resolve(context.Background(), s, o)
	if err != nil {
		t.Fatal(err)
	}
	readback(t, r)
	return r
}
func readback(t *testing.T, r inventory.Result) {
	t.Helper()
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var read inventory.Result
	if err = json.Unmarshal(data, &read); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r, read) {
		t.Fatal("JSON round trip changed result")
	}
}
func named(r inventory.Result, name string) []inventory.Component {
	var out []inventory.Component
	for _, c := range r.Document.Components {
		if c.Name == name {
			out = append(out, c)
		}
	}
	return out
}
func graph() snapshot {
	return files(map[string]string{
		"package.json":                                  `{"name":"app","version":"1.0.0","dependencies":{"a":"^1","alias":"npm:real@^2","@scope/p":"*"},"devDependencies":{"tool":"*"},"optionalDependencies":{"absent":"*"}}`,
		"node_modules/a/package.json":                   `{"name":"a","version":"1.0.0","dependencies":{"b":"*","shared":"^1"}}`,
		"node_modules/b/package.json":                   `{"name":"b","version":"1.0.0","dependencies":{"a":"*"}}`,
		"node_modules/alias/package.json":               `{"name":"real","version":"2.0.0"}`,
		"node_modules/@scope/p/package.json":            `{"name":"@scope/p","version":"3.0.0"}`,
		"node_modules/tool/package.json":                `{"name":"tool","version":"1.0.0","dependencies":{"shared":"^1","b":"2"}}`,
		"node_modules/tool/node_modules/b/package.json": `{"name":"b","version":"2.0.0"}`,
		"node_modules/shared/package.json":              `{"name":"shared","version":"1.2.0","dependencies":{"leaf":"*"}}`,
		"node_modules/leaf/package.json":                `{"name":"leaf","version":"1.0.0"}`,
		"node_modules/.bin/ignored":                     "irrelevant", "node_modules/README": "ordinary file is not an installation",
	})
}

func TestInstalledGraphAndContracts(t *testing.T) {
	s := graph()
	r := resolve(t, s, npminstalled.Options{})
	if r.Status != inventory.StatusComplete {
		t.Fatalf("%s %+v", r.Status, r.AllDiagnostics())
	}
	if len(named(r, "b")) != 2 || len(named(r, "real")) != 1 || len(named(r, "alias")) != 0 {
		t.Fatal("identity/alias/nested resolution", r.Document.Components)
	}
	if r.Origin.AnalyzerID != "scago-npm-installed" {
		t.Fatal(r.Origin)
	}
	byPath := map[string][]inventory.Node{}
	for _, n := range r.Document.Nodes {
		byPath[n.Context["npm_install_path"]] = append(byPath[n.Context["npm_install_path"]], n)
		if n.Context["npm_lock_record"] != "" {
			t.Fatal("fabricated lock evidence")
		}
	}
	if len(byPath["node_modules/shared"]) != 2 || len(byPath["node_modules/leaf"]) != 2 {
		t.Fatal("shared scopes collapsed")
	}
	for mask := range 8 {
		view, err := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
		if err != nil {
			t.Fatal(err)
		}
		readback(t, view)
		if mask&1 != 0 && len(named(view, "tool")) != 0 {
			t.Fatal("dev installation retained")
		}
		if mask&2 != 0 && len(named(view, "leaf")) != 0 {
			t.Fatal("transitive fact marked direct")
		}
		if mask&3 == 1 && len(named(view, "shared")) != 1 {
			t.Fatal("production shared path lost")
		}
	}
	for _, c := range inventory.ForMatching(r.Document).Components {
		if c.Version == "" || c.VersionSource != "installed_manifest" {
			t.Fatal(c)
		}
		for _, e := range c.Evidence {
			if e.Kind != inventory.EvidenceManifest {
				t.Fatal(e)
			}
		}
	}
	if !reflect.DeepEqual(r, resolve(t, s, npminstalled.Options{})) {
		t.Fatal("nondeterministic observations")
	}
}

func TestUnreferencedAndMissingRoot(t *testing.T) {
	for _, root := range []string{`{"name":"app","dependencies":{"a":"*"}}`, "", `null`} {
		s := files(map[string]string{"node_modules/a/package.json": `{"name":"a","version":"1.0.0"}`, "node_modules/extra/package.json": `{"name":"extra","version":"2.0.0"}`})
		if root != "" {
			s.MapFS["package.json"] = &fstest.MapFile{Data: []byte(root)}
		}
		r := resolve(t, s, npminstalled.Options{})
		if r.Status != inventory.StatusPartial || len(inventory.ForMatching(r.Document).Components) != 2 {
			t.Fatal("unreferenced facts lost", r)
		}
		for _, n := range r.Document.Nodes {
			if n.Context["npm_install_path"] == "node_modules/extra" && n.Directness != inventory.DirectnessUnknown {
				t.Fatal("invented root path", n)
			}
		}
	}
}

func TestLimitRetainsObservedFacts(t *testing.T) {
	s := files(map[string]string{"package.json": `{"name":"app","dependencies":{"a":"*","b":"*","c":"*"}}`, "node_modules/a/package.json": `{"name":"a","version":"1.0.0","dependencies":{"c":"*"}}`, "node_modules/b/package.json": `{"name":"b","version":"1.0.0"}`, "node_modules/c/package.json": `{"name":"c","version":"1.0.0"}`})
	r, err := npminstalled.Resolve(context.Background(), s, npminstalled.Options{Path: "package.json", MaxRelations: 1})
	if !errors.Is(err, npminstalled.ErrLimit) || r.Status != inventory.StatusPartial {
		t.Fatalf("%s %v", r.Status, err)
	}
	readback(t, r)
	if len(inventory.ForMatching(r.Document).Components) != 3 || len(r.Document.Relations) != 1 || len(r.Document.Declarations) != 3 {
		t.Fatal("known facts/declarations lost", r.Document)
	}
	for mask := range 8 {
		v, e := r.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
		if e != nil || v.Status != inventory.StatusPartial || len(inventory.ForMatching(v.Document).Components) != 3 {
			t.Fatalf("mask%d: %v %+v", mask, e, v)
		}
	}
	if resolve(t, s, npminstalled.Options{}).Status != inventory.StatusComplete {
		t.Fatal("normal graph failed")
	}
}

func TestMissingDiagnosticProjection(t *testing.T) {
	s := files(map[string]string{"package.json": `{"name":"app","dependencies":{"a":"*"}}`, "node_modules/a/package.json": `{"name":"a","version":"1.0.0","dependencies":{"b":"*"}}`, "node_modules/b/package.json": `{"name":"b","version":"1.0.0","dependencies":{"missing":"*"}}`})
	r := resolve(t, s, npminstalled.Options{})
	if r.Status != inventory.StatusPartial {
		t.Fatal(r.Status)
	}
	v, e := r.ForScope(inventory.Scope{DirectOnly: true})
	if e != nil || v.Status != inventory.StatusComplete || len(v.AllDiagnostics()) != 0 {
		t.Fatal("removed owner left a coverage gap", e, v)
	}
}

func TestInternalLinksAndCanonicalResolution(t *testing.T) {
	s := files(map[string]string{
		"package.json":                           `{"name":"app","dependencies":{"ws":"file:packages/ws","alias":"npm:ws@^1"}}`,
		"packages/ws/package.json":               `{"name":"ws","version":"1.0.0","dependencies":{"dep":"^2"}}`,
		"packages/node_modules/dep/package.json": `{"name":"dep","version":"2.0.0"}`,
		"node_modules/dep/package.json":          `{"name":"dep","version":"1.0.0"}`,
	})
	s.link("node_modules/ws", "../packages/ws")
	s.link("node_modules/alias", "../packages/ws")
	r := resolve(t, s, npminstalled.Options{})
	// The conflicting hoisted dep is a disconnected fact, not the ws dependency.
	if r.Status != inventory.StatusPartial || len(named(r, "ws")) != 1 || len(named(r, "dep")) != 2 {
		t.Fatal(r.Status, r.AllDiagnostics())
	}
	for _, n := range r.Document.Nodes {
		if n.Context["npm_install_path"] == "packages/ws" {
			t.Fatal("source-only target emitted as an installation")
		}
	}
	nodes := map[string]inventory.Node{}
	for _, n := range r.Document.Nodes {
		nodes[n.ID] = n
	}
	for _, e := range r.Document.Relations {
		from, to := nodes[e.From], nodes[e.To]
		if strings.HasPrefix(from.Context["npm_install_path"], "node_modules/") && strings.Contains(from.Context["npm_real_path"], "packages/ws") && to.Context["npm_install_path"] != "packages/node_modules/dep" {
			t.Fatal("link lookup used logical path", from, to)
		}
	}
	delete(s.MapFS, "node_modules/dep/package.json")
	if resolve(t, s, npminstalled.Options{}).Status != inventory.StatusComplete {
		t.Fatal("valid links were not verified")
	}
	// Intermediate links are checked too.
	s.link("packages", "sources")
	s.MapFS["sources/ws/package.json"] = s.MapFS["packages/ws/package.json"]
	s.MapFS["sources/node_modules/dep/package.json"] = s.MapFS["packages/node_modules/dep/package.json"]
	delete(s.MapFS, "packages/ws/package.json")
	delete(s.MapFS, "packages/node_modules/dep/package.json")
	r = resolve(t, s, npminstalled.Options{})
	if len(named(r, "ws")) != 1 || len(named(r, "dep")) != 1 {
		t.Fatal("intermediate link lost facts")
	}
}

func TestUnsafeLinksAndBadMetadata(t *testing.T) {
	for _, target := range []string{"../../outside", "/absolute", "C:/host", "..\\host", "missing", "cycle", "../node_modules/bad"} {
		t.Run(target, func(t *testing.T) {
			s := files(map[string]string{"package.json": `{"name":"app","dependencies":{"bad":"*","good":"*"}}`, "node_modules/good/package.json": `{"name":"good","version":"1.0.0"}`})
			s.link("node_modules/bad", target)
			s.link("node_modules/cycle", "bad")
			r := resolve(t, s, npminstalled.Options{})
			if r.Status != inventory.StatusPartial || len(named(r, "good")) != 1 || len(named(r, "bad")) != 0 {
				t.Fatal("unsafe link lost unrelated facts or fabricated target", r)
			}
		})
	}
	for _, body := range []string{`null`, `{"name":"bad","name":"bad","version":"1.0.0"}`, `{"version":"1.0.0"}`, `{"name":"bad","version":"https://host/x"}`} {
		s := files(map[string]string{"package.json": `{"name":"app","dependencies":{"bad":"*"}}`, "node_modules/bad/package.json": body})
		r := resolve(t, s, npminstalled.Options{})
		if r.Status != inventory.StatusPartial || len(inventory.ForMatching(r.Document).Components) != 0 {
			t.Fatal("unverified identity became matching candidate", r)
		}
	}
}

func TestBudgetsAndPreconditions(t *testing.T) {
	for _, o := range []npminstalled.Options{{Path: "../package.json"}, {Path: "package.json", MaxBytes: -1}, {Path: "package.json", MaxEntries: npminstalled.DefaultMaxEntries + 1}, {Path: "package.json", MaxLinkHops: -1}} {
		if _, err := npminstalled.Resolve(nil, graph(), o); err == nil {
			t.Fatal("invalid options accepted", o)
		}
	}
	if _, err := npminstalled.Resolve(nil, noLinks{fstest.MapFS{}}, npminstalled.Options{Path: "package.json"}); !errors.Is(err, npminstalled.ErrInput) {
		t.Fatal("unverifiable FS accepted", err)
	}
	for _, o := range []npminstalled.Options{{Path: "package.json", MaxBytes: 300}, {Path: "package.json", MaxPackages: 1}, {Path: "package.json", MaxEntries: 2}} {
		r, err := npminstalled.Resolve(nil, graph(), o)
		if !errors.Is(err, npminstalled.ErrLimit) || r.Status != inventory.StatusPartial {
			t.Fatalf("%+v: %v %s", o, err, r.Status)
		}
		readback(t, r)
	}
	s := graph()
	s.link("node_modules/link", "../chain1")
	s.link("chain1", "chain2")
	s.link("chain2", "node_modules/a")
	if _, err := npminstalled.Resolve(nil, s, npminstalled.Options{Path: "package.json", MaxLinkHops: 1}); !errors.Is(err, npminstalled.ErrLimit) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := npminstalled.Resolve(ctx, graph(), npminstalled.Options{Path: "package.json"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestFingerprintAndNestedRoot(t *testing.T) {
	s := graph()
	before := resolve(t, s, npminstalled.Options{}).Origin.InputFingerprint
	s.MapFS["node_modules/unused/package.json"] = &fstest.MapFile{Data: []byte(`{"name":"unused","version":"1.0.0"}`)}
	if resolve(t, s, npminstalled.Options{}).Origin.InputFingerprint == before {
		t.Fatal("membership not fingerprinted")
	}
	nested := snapshot{fstest.MapFS{}}
	for k, v := range graph().MapFS {
		nested.MapFS["project/"+k] = v
	}
	r := resolve(t, nested, npminstalled.Options{Path: "project/package.json"})
	if r.Status != inventory.StatusComplete {
		t.Fatal(r.AllDiagnostics())
	}
	delete(nested.MapFS, "project/node_modules/alias/package.json")
	nested.link("project/node_modules/alias", "../../other")
	nested.MapFS["other/package.json"] = &fstest.MapFile{Data: []byte(`{"name":"real","version":"2.0.0"}`)}
	a := resolve(t, nested, npminstalled.Options{Path: "project/package.json"}).Origin.InputFingerprint
	nested.link("project/node_modules/alias", "../../second")
	nested.MapFS["second/package.json"] = nested.MapFS["other/package.json"]
	if resolve(t, nested, npminstalled.Options{Path: "project/package.json"}).Origin.InputFingerprint == a {
		t.Fatal("link target not fingerprinted")
	}
}

func TestNativeRootSnapshot(t *testing.T) {
	dir := t.TempDir()
	for k, v := range graph().MapFS {
		p := filepath.Join(dir, filepath.FromSlash(k))
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, v.Data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	r := resolve(t, root.FS(), npminstalled.Options{})
	if r.Status != inventory.StatusComplete {
		t.Fatal(r.AllDiagnostics())
	}
}

func TestInstalledConsumerContracts(t *testing.T) {
	s := graph()
	s.MapFS["node_modules/orphan/package.json"] = &fstest.MapFile{Data: []byte(`{"name":"orphan","version":"2.0.0"}`)}
	r := resolve(t, s, npminstalled.Options{})
	bound, e := r.WithOrigin(inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: "consumer", RunID: "run/installed"})
	if e != nil {
		t.Fatal(e)
	}
	readback(t, bound)
	if bound.Status != r.Status {
		t.Fatal("origin binding concealed coverage")
	}
	data, e := sbom.MarshalCycloneDXResult(bound)
	if e != nil {
		t.Fatal(e)
	}
	parsed, e := sbom.Parse(data, sbom.FormatCycloneDXJSON, "installed.cdx.json", 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	purls := func(d inventory.Document) map[string]bool {
		out := map[string]bool{}
		for _, c := range inventory.ForMatching(d).Components {
			out[c.PURL] = true
		}
		return out
	}
	if !reflect.DeepEqual(purls(bound.Document), purls(parsed.Document)) {
		t.Fatal("SBOM lost matching candidates")
	}
	gap := false
	for _, d := range parsed.Document.Diagnostics {
		gap = gap || d.Incomplete()
	}
	if !gap {
		t.Fatal("SBOM concealed partial status")
	}
}

func TestNamedAncestorLookupBoundary(t *testing.T) {
	s := files(map[string]string{
		"project/package.json":                        `{"name":"app","dependencies":{"ws":"*"}}`,
		"sources/ws/package.json":                     `{"name":"ws","version":"1.0.0","dependencies":{"dep":"^2","good":"*"}}`,
		"node_modules/dep/package.json":               `{"name":"dep","version":"2.0.0"}`,
		"sources/node_modules/good/package.json":      `{"name":"good","version":"1.0.0"}`,
		"sources/node_modules/unrelated/package.json": `{"name":"unrelated","version":"1.0.0"}`,
	})
	s.link("project/node_modules/ws", "../../sources/ws")
	r := resolve(t, s, npminstalled.Options{Path: "project/package.json"})
	if r.Status != inventory.StatusComplete || len(named(r, "dep")) != 1 || len(named(r, "good")) != 1 || len(named(r, "unrelated")) != 0 {
		t.Fatal("ancestor lookup scanned unrelated installations", r.AllDiagnostics())
	}
	// A nearer dangling link must block fallback to the compatible ancestor.
	s.link("sources/node_modules/dep", "../missing")
	r = resolve(t, s, npminstalled.Options{Path: "project/package.json"})
	if r.Status != inventory.StatusPartial || len(named(r, "dep")) != 0 || len(named(r, "good")) != 1 {
		t.Fatal("dangling link bypassed, or unrelated requirement skipped", r.AllDiagnostics())
	}
}

type cancelSnapshot struct {
	snapshot
	cancel context.CancelFunc
}

func (s cancelSnapshot) Lstat(name string) (fs.FileInfo, error) {
	if name == "node_modules/b" {
		s.cancel()
	}
	return s.snapshot.Lstat(name)
}
func TestCancellationRetainsObservedIdentity(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := cancelSnapshot{graph(), cancel}
	r, e := npminstalled.Resolve(ctx, s, npminstalled.Options{Path: "package.json"})
	if !errors.Is(e, context.Canceled) || len(named(r, "a")) != 1 {
		t.Fatal("cancellation lost already observed identity", e, r.Document.Components)
	}
	readback(t, r)
}

func TestNativeRelativeLinks(t *testing.T) {
	dir := t.TempDir()
	for k, v := range map[string]string{"package.json": `{"name":"app","dependencies":{"ws":"file:sources/ws"}}`, "sources/ws/package.json": `{"name":"ws","version":"1.0.0"}`} {
		p := filepath.Join(dir, filepath.FromSlash(k))
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.MkdirAll(filepath.Join(dir, "node_modules"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(filepath.FromSlash("../sources/ws"), filepath.Join(dir, "node_modules/ws")); e != nil {
		t.Skipf("native symlink unavailable: %v", e)
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	r := resolve(t, root.FS(), npminstalled.Options{})
	if r.Status != inventory.StatusComplete || len(named(r, "ws")) != 1 {
		t.Fatal(r.AllDiagnostics())
	}
	// A real outside link is never opened, even when the target exists.
	outside := t.TempDir()
	if e := os.WriteFile(filepath.Join(outside, "package.json"), []byte(`{"name":"outside","version":"1.0.0"}`), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(outside, filepath.Join(dir, "node_modules/outside")); e != nil {
		t.Fatal(e)
	}
	r = resolve(t, root.FS(), npminstalled.Options{})
	if r.Status != inventory.StatusPartial || len(named(r, "outside")) != 0 || len(named(r, "ws")) != 1 {
		t.Fatal("outside native link was consumed", r)
	}
}

func TestVirtualStoreLinksAndNoHostDiscovery(t *testing.T) {
	s := files(map[string]string{
		"package.json": `{"name":"app","dependencies":{"pkg":"*"}}`,
		"node_modules/.pnpm/pkg@1/node_modules/pkg/package.json": `{"name":"pkg","version":"1.0.0","dependencies":{"dep":"^2"}}`,
		"node_modules/.pnpm/dep@2/node_modules/dep/package.json": `{"name":"dep","version":"2.0.0"}`,
		"node_modules/.pnpm/unrelated/package.json":              "malformed and must not be inspected",
		"other/node_modules/unrelated/package.json":              "malformed and must not be inspected",
		".npmrc": "must not be read", "package-lock.json": "must not be read",
	})
	s.link("node_modules/pkg", ".pnpm/pkg@1/node_modules/pkg")
	s.link("node_modules/.pnpm/pkg@1/node_modules/dep", "../../dep@2/node_modules/dep")
	r := resolve(t, s, npminstalled.Options{})
	if r.Status != inventory.StatusComplete || len(inventory.ForMatching(r.Document).Components) != 2 {
		t.Fatal("virtual store links failed or unrelated paths scanned", r.AllDiagnostics())
	}
	before := r.Origin.InputFingerprint
	s.MapFS[".npmrc"].Data = []byte("changed host-like configuration")
	s.MapFS["package-lock.json"].Data = []byte("changed lock")
	if resolve(t, s, npminstalled.Options{}).Origin.InputFingerprint != before {
		t.Fatal("implicit configuration/lock discovery")
	}
}
