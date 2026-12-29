package mavenexec

import (
	"io"
	"os"
	"reflect"
	"sort"
	"testing"

	"github.com/winezer0/scago/inventory"
)

// TestNativePluginTreeOracle reads preserved output from the reviewed synthetic
// reactor. It does not execute Maven, discover host configuration or turn a tree
// parser check into a claim that command-mode execution has been implemented.
func TestNativePluginTreeOracle(t *testing.T) {
	filename := os.Getenv("SCAGO_MAVEN_NATIVE_TREE_ORACLE")
	if filename == "" {
		t.Skip("set SCAGO_MAVEN_NATIVE_TREE_ORACLE to dependency-plugin 3.9.0 synthetic reactor output")
	}
	file, err := os.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	const maxOracleBytes = 2 << 20
	data, readErr := io.ReadAll(io.LimitReader(file, maxOracleBytes+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil || len(data) > maxOracleBytes {
		t.Fatalf("read=%v close=%v bytes=%d", readErr, closeErr, len(data))
	}
	result := readTreeResult(t, string(data), treeOptions{})
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 3 || len(result.Document.ProjectComponents) != 3 || len(result.Document.Components) != 6 || len(result.Document.Nodes) != 10 || len(result.Document.Relations) != 7 {
		t.Fatalf("native reactor facts changed: status=%s graphs=%d projects=%d packages=%d nodes=%d relations=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), len(result.Document.ProjectComponents), len(result.Document.Components), len(result.Document.Nodes), len(result.Document.Relations), result.AllDiagnostics())
	}
	assertNativeOracleOccurrences(t, result.Document)
	for _, test := range []struct {
		name  string
		scope inventory.Scope
		want  []string
	}{
		{"direct", inventory.Scope{DirectOnly: true}, []string{"aux@5", "library@2", "library@9", "tests@4?classifier=tests"}},
		{"production", inventory.Scope{ExcludeDev: true}, []string{"aux@5", "library@2", "library@9", "shared@3"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			view, err := result.ForScope(test.scope)
			if err != nil || view.Status != inventory.StatusComplete {
				t.Fatalf("scope status=%s error=%v", view.Status, err)
			}
			var got []string
			for _, component := range view.Document.Components {
				got = append(got, component.PURL)
			}
			want := make([]string, len(test.want))
			for i, suffix := range test.want {
				want[i] = "pkg:maven/scago.oracle.tree/" + suffix
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("candidates=%v want=%v", got, want)
			}
		})
	}
}

type oracleOccurrence struct {
	project, purl, directness, scope string
	optional                         bool
}

func assertNativeOracleOccurrences(t *testing.T, document inventory.Document) {
	t.Helper()
	components := map[string]inventory.Component{}
	declarations := map[string][]inventory.Declaration{}
	for _, component := range append(append([]inventory.Component(nil), document.Components...), document.ProjectComponents...) {
		components[component.ID] = component
		for _, declaration := range component.Declarations {
			declarations[declaration.NodeID] = append(declarations[declaration.NodeID], declaration)
		}
	}
	projects := map[string]string{}
	for _, node := range document.Nodes {
		if node.Project {
			projects[node.GraphID] = components[node.ComponentID].Name
		}
	}
	var got []oracleOccurrence
	for _, node := range document.Nodes {
		if node.Project {
			continue
		}
		values := declarations[node.ID]
		if len(values) != 1 || values[0].Optional == nil || values[0].Version != "" || values[0].DeclaredScope != "" {
			t.Fatalf("native output lost optional or invented syntax: %+v", values)
		}
		got = append(got, oracleOccurrence{projects[node.GraphID], components[node.ComponentID].PURL, node.Directness, values[0].EffectiveScope, *values[0].Optional})
	}
	want := []oracleOccurrence{
		{"left", "pkg:maven/scago.oracle.tree/library@2", inventory.DirectnessDirect, "compile", false},
		{"left", "pkg:maven/scago.oracle.tree/shared@3", inventory.DirectnessTransitive, "runtime", false},
		{"left", "pkg:maven/scago.oracle.tree/test-leaf@6", inventory.DirectnessTransitive, "test", true},
		{"left", "pkg:maven/scago.oracle.tree/tests@4?classifier=tests", inventory.DirectnessDirect, "test", true},
		{"right", "pkg:maven/scago.oracle.tree/aux@5", inventory.DirectnessDirect, "provided", true},
		{"right", "pkg:maven/scago.oracle.tree/library@9", inventory.DirectnessDirect, "runtime", false},
		{"right", "pkg:maven/scago.oracle.tree/shared@3", inventory.DirectnessTransitive, "runtime", false},
	}
	sort.Slice(got, func(i, j int) bool { return got[i].project+got[i].purl < got[j].project+got[j].purl })
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("occurrences=%+v want=%+v", got, want)
	}
}
