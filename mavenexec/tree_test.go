package mavenexec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

const treeFixture = `{"groupId":"g","artifactId":"app","version":"1","type":"pom","scope":"","classifier":"","optional":"false","children":[{"groupId":"g","artifactId":"library","version":"2","type":"jar","scope":"compile","classifier":"","optional":"false","children":[{"groupId":"g","artifactId":"shared","version":"3","type":"jar","scope":"runtime","classifier":"","optional":"false"}]},{"groupId":"g","artifactId":"tests","version":"4","type":"jar","scope":"test","classifier":"tests","optional":"true","children":[{"groupId":"g","artifactId":"shared","version":"3","type":"jar","scope":"test","classifier":"","optional":"true"}]}]}`

func readTreeResult(t *testing.T, input string, options treeOptions) inventory.Result {
	t.Helper()
	options.Origin = inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: "scago-command"}
	options.Entry = "pom.xml"
	document, err := readDependencyTrees(context.Background(), strings.NewReader(input), options)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inventory.NewResult(document, inventory.Execution{Status: inventory.StatusComplete})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestNativeTreesPreserveOccurrencesWithoutInventingDeclarations(t *testing.T) {
	result := readTreeResult(t, treeFixture, treeOptions{})
	if result.Status != inventory.StatusComplete || len(result.Document.Components) != 3 || len(result.Document.Nodes) != 5 || len(result.Document.Relations) != 4 || len(result.Document.Graphs) != 1 {
		t.Fatalf("unexpected tree: %+v", result)
	}
	if result.Document.Graphs[0].Module != "" || result.Document.Graphs[0].Scenario != "" || result.Document.Graphs[0].OriginalRef != "tree:0" {
		t.Fatal("native tree invented source module or target hypothesis")
	}
	optionalByScope := map[string]bool{}
	for _, component := range result.Document.Components {
		if component.DeclaredVersion != "" || component.VersionSource != inventory.VersionSourceResolved {
			t.Fatal("resolved version used as original declaration")
		}
		for _, declaration := range component.Declarations {
			if declaration.Version != "" || declaration.DeclaredScope != "" || len(declaration.Exclusions) != 0 || len(declaration.Conditions) != 0 || declaration.Optional == nil {
				t.Fatal("native mapping fabricated syntax or lost optional")
			}
			if component.Name == "shared" {
				optionalByScope[declaration.EffectiveScope] = *declaration.Optional
			}
		}
	}
	if !reflect.DeepEqual(optionalByScope, map[string]bool{treeScopeRuntime: false, treeScopeTest: true}) {
		t.Fatalf("shared package collapsed path-specific optional values: %v", optionalByScope)
	}
	for _, test := range []struct {
		name  string
		scope inventory.Scope
		want  []string
	}{
		{"direct", inventory.Scope{DirectOnly: true}, []string{"pkg:maven/g/library@2", "pkg:maven/g/tests@4?classifier=tests"}},
		{"production", inventory.Scope{ExcludeDev: true}, []string{"pkg:maven/g/library@2", "pkg:maven/g/shared@3"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			view, err := result.ForScope(test.scope)
			if err != nil {
				t.Fatal(err)
			}
			var purls []string
			for _, component := range view.Document.Components {
				purls = append(purls, component.PURL)
			}
			sort.Strings(purls)
			if !reflect.DeepEqual(purls, test.want) || view.Status != inventory.StatusComplete {
				t.Fatalf("view=%v status=%s", purls, view.Status)
			}
		})
	}
}

func TestNativeReactorGraphsRemainIndependent(t *testing.T) {
	second := strings.ReplaceAll(treeFixture, `"artifactId":"app"`, `"artifactId":"second"`)
	second = strings.ReplaceAll(second, `"artifactId":"library","version":"2"`, `"artifactId":"library","version":"9"`)
	result := readTreeResult(t, treeFixture+"\n"+second, treeOptions{})
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || len(result.Document.ProjectComponents) != 2 || len(result.Document.Nodes) != 10 || len(result.Document.Relations) != 8 {
		t.Fatal("reactor graphs collapsed")
	}
	if err := inventory.ValidateReferences(result.Document); err != nil {
		t.Fatal(err)
	}
	for _, graph := range result.Document.Graphs {
		count := 0
		for _, node := range result.Document.Nodes {
			if node.GraphID == graph.ID {
				count++
			}
		}
		if count != 5 {
			t.Fatalf("graph occurrence count=%d", count)
		}
	}
}

func TestTreeMetadataAfterChildrenDoesNotChangePaths(t *testing.T) {
	input := `{"children":[{"groupId":"g","artifactId":"library","version":"2","type":"jar","scope":"compile","optional":"false"}],"optional":"false","scope":"","type":"pom","version":"1","artifactId":"app","groupId":"g"}`
	result := readTreeResult(t, input, treeOptions{})
	if result.Status != inventory.StatusComplete || len(result.Document.Components) != 1 || result.Document.Components[0].PURL != "pkg:maven/g/library@2" || result.Document.ProjectComponents[0].PURL != "pkg:maven/g/app@1?type=pom" {
		t.Fatal("field ordering changed tree semantics")
	}
}

func TestNativeTreeFailuresKeepConfirmedCandidates(t *testing.T) {
	for _, test := range []struct{ name, suffix string }{
		{"truncated module", `{"groupId":"later","artifactId":`},
		{"not a tree", `[]`},
		{"raw diagnostic redacted", `secret-private-log`},
		{"duplicate field", `{"groupId":"g","artifactId":"other","version":"1","version":"2"}`},
		{"missing coordinates", `{}`},
		{"wrong field type", `{"groupId":123}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := readTreeResult(t, treeFixture+test.suffix, treeOptions{})
			if result.Status != inventory.StatusPartial || len(inventory.ForMatching(result.Document).Components) != 3 {
				t.Fatal("later failure discarded a confirmed tree")
			}
			for _, issue := range result.AllDiagnostics() {
				if strings.Contains(issue.Message, "secret-private-log") {
					t.Fatal("raw output disclosed")
				}
			}
		})
	}
	for _, test := range []struct{ name, original, replacement, version string }{
		{"scope", `"scope":"compile"`, `"scope":"invalid"`, "1"},
		{"optional", `"optional":"false"`, `"optional":"invalid"`, "1"},
		{"version expression", `"version":"1"`, `"version":"${missing}"`, ""},
		{"unknown field", `"scope":"compile"`, `"scope":"compile","unmodelled":"value"`, "1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			child := strings.Replace(`{"groupId":"g","artifactId":"known","version":"1","type":"jar","scope":"compile","optional":"false"}`, test.original, test.replacement, 1)
			source := `{"groupId":"g","artifactId":"app","version":"1","type":"pom","children":[` + child + `]}`
			result := readTreeResult(t, source, treeOptions{})
			if result.Status != inventory.StatusPartial || len(result.Document.Components) != 1 || result.Document.Components[0].Version != test.version {
				t.Fatal("invalid node lost or considered complete")
			}
		})
	}
	duplicate := readTreeResult(t, `{"groupId":"g","artifactId":"app","version":"1","version":"2","type":"pom"}`, treeOptions{})
	if duplicate.Document.ProjectComponents[0].Version != "" {
		t.Fatal("ambiguous selected version arbitrarily chosen")
	}
}

func TestNativeTreeLimitsAndEmptyOutputArePartial(t *testing.T) {
	for _, test := range []struct {
		name    string
		options treeOptions
		partial bool
	}{
		{"exact bytes", treeOptions{MaxBytes: int64(len(treeFixture))}, false},
		{"bytes", treeOptions{MaxBytes: int64(len(treeFixture) - 1)}, true},
		{"nodes", treeOptions{Limits: inventory.Limits{Nodes: 3}}, true},
		{"components", treeOptions{Limits: inventory.Limits{Components: 2}}, true},
		{"edges", treeOptions{Limits: inventory.Limits{Edges: 2}}, true},
		{"depth", treeOptions{MaxDepth: 1}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := readTreeResult(t, treeFixture, test.options)
			if (result.Status == inventory.StatusPartial) != test.partial {
				t.Fatalf("status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
			}
			if len(result.Document.Nodes) == 0 {
				t.Fatal("limit discarded earlier records")
			}
		})
	}
	result := readTreeResult(t, " \n", treeOptions{})
	if result.Status == inventory.StatusComplete || len(result.Document.Nodes) != 0 {
		t.Fatal("empty command output establishes coverage")
	}
}

func TestNativeTreeCancellationInputFailureAndInvalidOptions(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := readDependencyTrees(ctx, strings.NewReader(treeFixture), treeOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel=%v", err)
	}
	for _, options := range []treeOptions{{MaxBytes: -1}, {MaxDepth: -1}, {Limits: inventory.Limits{Nodes: -1}}} {
		if _, err := readDependencyTrees(context.Background(), strings.NewReader(treeFixture), options); err == nil {
			t.Fatal("invalid options accepted")
		}
	}
	document, err := readDependencyTrees(context.Background(), io.MultiReader(strings.NewReader(treeFixture), failingTreeInput{}), treeOptions{})
	if err != nil || len(document.Nodes) != 5 || len(document.Diagnostics) == 0 {
		t.Fatal("input failure lost confirmed records")
	}
}

type failingTreeInput struct{}

func (failingTreeInput) Read([]byte) (int, error) { return 0, fmt.Errorf("secret-private-log") }
