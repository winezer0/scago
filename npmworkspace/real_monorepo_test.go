package npmworkspace

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"reflect"
	"slices"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
	"github.com/winezer0/scago/sbom"
)

func TestExternalMonorepoSnapshot(t *testing.T) {
	dir := os.Getenv("SCAGO_NPM_MONOREPO_ROOT")
	if dir == "" {
		t.Skip("SCAGO_NPM_MONOREPO_ROOT not configured")
	}
	member := os.Getenv("SCAGO_NPM_MONOREPO_MEMBER")
	if member == "" {
		t.Fatal("set SCAGO_NPM_MONOREPO_MEMBER to a known root-workspace manifest")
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
	source := root.FS()
	before := monorepoInputs(t, source)
	r, err := verified(t, source, Options{Root: "."})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Document.Analysis.DiscoveryComplete {
		t.Fatal("monorepo discovery incomplete")
	}
	if len(r.Document.Analysis.Inputs) != len(before) {
		t.Fatalf("inputs=%d raw dependency files=%d", len(r.Document.Analysis.Inputs), len(before))
	}
	for name := range before {
		inputByPath(t, r, name)
	}
	input := inputByPath(t, r, member)
	if input.Role != inventory.InputModule || !slices.Contains(input.Owners, manifestName) {
		t.Fatal("real workspace ownership lost", input)
	}
	if !slices.ContainsFunc(input.Selections, func(s inventory.InputSelection) bool {
		return s.Entry == lockName && s.State == inventory.SelectionActive
	}) {
		t.Fatal("root lock did not cover the workspace importer", input)
	}
	baselines := map[string]inventory.Result{}
	for name := range before {
		if !isLock(path.Base(name)) {
			continue
		}
		base, e := npmlock.Resolve(context.Background(), source, npmlock.Options{Path: name})
		if e != nil {
			t.Fatal(e)
		}
		baselines[name] = base
		found := false
		for _, project := range r.Document.Analysis.Projects {
			if project.Entry == name {
				found = true
				if project.Status != base.Status {
					t.Fatalf("%s changed project status", name)
				}
			}
		}
		if !found {
			t.Fatalf("independent lock project missing: %s", name)
		}
	}
	if len(baselines) < 2 {
		t.Fatal("acceptance requires a workspace and an independent nested lock project")
	}
	for mask := 0; mask < 8; mask++ {
		scope := inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0}
		view, e := r.ForScope(scope)
		if e != nil {
			t.Fatal(e)
		}
		for name, baseline := range baselines {
			want, e := baseline.ForScope(scope)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(graphFacts(t, view, name), graphFacts(t, want, name)) {
				t.Fatalf("scope %d changed the graph for %s", mask, name)
			}
		}
		checkSnapshotSBOM(t, view)
	}
	// Fixtures or other unowned manifests remain independent inputs. Their
	// presence is reported, never used to inflate the real workspace-member count.
	for name := range before {
		if path.Base(name) != manifestName {
			continue
		}
		input := inputByPath(t, r, name)
		if len(input.Selections) == 0 {
			t.Fatalf("manifest neither selected nor retained: %s", name)
		}
	}
	again, err := Analyze(context.Background(), dir, Options{})
	if err != nil || !reflect.DeepEqual(r, again) {
		t.Fatal("managed monorepo differs from the borrowed snapshot", err)
	}
	if !reflect.DeepEqual(before, monorepoInputs(t, source)) {
		t.Fatal("monorepo inputs changed during acceptance")
	}
	codes := map[string]int{}
	for _, d := range r.AllDiagnostics() {
		codes[d.Code]++
	}
	t.Logf("monorepo snapshot: inputs=%d projects=%d locked projects=%d matching=%d nodes=%d relations=%d status=%s diagnostic groups=%v", len(before), len(r.Document.Analysis.Projects), len(baselines), len(purls(r)), len(r.Document.Nodes), len(r.Document.Relations), r.Status, codes)
	t.Logf("input SHA256: root manifest=%s root lock=%s member=%s", before[manifestName], before[lockName], before[member])
	logSnapshotCoverage(t, r)
}

// Independent filesystem observation, without invoking the source selector or
// reproducing its workspace matching or dependency resolution rules.
func monorepoInputs(t *testing.T, source fs.FS) map[string]string {
	t.Helper()
	hashes := map[string]string{}
	entries := 0
	err := fs.WalkDir(source, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		entries++
		if entries > DefaultMaxEntries {
			return ErrLimit
		}
		if d.IsDir() && (path.Base(name) == modulesName || excluded(path.Base(name))) {
			return fs.SkipDir
		}
		base := path.Base(name)
		if d.Type().IsRegular() && (base == manifestName || isLock(base) || otherLock(base)) {
			snapshotBytes(t, source, name, hashes)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return hashes
}

// Compare semantic facts without producer-generated IDs or merged component
// summaries. Each lock's graph must retain its original entry and module scope.
func graphFacts(t *testing.T, r inventory.Result, entry string) []string {
	t.Helper()
	graphs := map[string]inventory.Graph{}
	for _, g := range r.Document.Graphs {
		graphs[g.ID] = g
	}
	components := map[string]inventory.Component{}
	for _, list := range [][]inventory.Component{r.Document.Components, r.Document.ProjectComponents} {
		for _, c := range list {
			components[c.ID] = c
		}
	}
	nodes := map[string]string{}
	facts := map[string]bool{}
	for _, n := range r.Document.Nodes {
		g := graphs[n.GraphID]
		if g.Entry != entry {
			continue
		}
		value := []any{g.Entry, g.Module, n.Context, n.Project, n.Directness, n.Purpose, components[n.ComponentID].PURL}
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		nodes[n.ID] = string(data)
		facts["node:"+string(data)] = true
	}
	for _, edge := range r.Document.Relations {
		if from := nodes[edge.From]; from != "" {
			facts["edge:"+from+"->"+nodes[edge.To]+":"+edge.Relationship] = true
		}
	}
	declarations := func(list []inventory.Declaration) {
		for _, d := range list {
			if node := nodes[d.NodeID]; node != "" {
				d.ID = ""
				d.NodeID = node
				d.Evidence = nil
				data, err := json.Marshal(d)
				if err != nil {
					t.Fatal(err)
				}
				facts["declaration:"+string(data)] = true
			}
		}
	}
	declarations(r.Document.Declarations)
	for _, c := range r.Document.Components {
		declarations(c.Declarations)
	}
	for _, c := range r.Document.ProjectComponents {
		declarations(c.Declarations)
	}
	var out []string
	for key := range facts {
		out = append(out, key)
	}
	slices.Sort(out)
	return out
}

func checkSnapshotSBOM(t *testing.T, r inventory.Result) {
	t.Helper()
	data, err := sbom.MarshalCycloneDXResult(r)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sbom.Parse(data, sbom.FormatCycloneDXJSON, "real-snapshot.cdx.json", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(purls(r), purls(inventory.Result{Document: parsed.Document})) {
		t.Fatal("SBOM changed matching candidates")
	}
	if r.Status == inventory.StatusPartial && !slices.ContainsFunc(parsed.Document.Diagnostics, func(d inventory.Diagnostic) bool { return d.Incomplete() }) {
		t.Fatal("SBOM concealed partial coverage")
	}
}

func logSnapshotCoverage(t *testing.T, r inventory.Result) {
	t.Helper()
	count := 0
	for _, d := range r.AllDiagnostics() {
		if !d.Incomplete() {
			continue
		}
		location := ""
		for _, e := range d.Evidence {
			if e.Location != nil {
				location = e.Location.Path
				break
			}
		}
		t.Logf("coverage gap: %s path=%s context=%v message=%s", d.Code, location, d.Context, d.Message)
		count++
		if count == 5 {
			break
		}
	}
}
