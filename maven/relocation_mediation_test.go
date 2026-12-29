package maven

import (
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
)

// Maven 3.9.9 / Resolver 1.9.22 oracle cases: relocation aliases form conflict
// groups, siblings prefer the greater acceptable version, and another path's
// hard constraint can reselect the original descriptor before its redirect.
func TestRelocationVersionReselectionAndCanonicalConstraints(t *testing.T) {
	for _, test := range []struct {
		name, roots, current2 string
		wantCurrent, wantLast []string
	}{
		{"redirected range joins the original alias group", fixtureDependency("old", "1", "") + fixtureDependency("current", "[2]", ""), relocationXML(`<artifactId>last</artifactId><version>3</version>`), nil, []string{"3"}},
		{"same identity range reselects expansion", fixtureDependency("old", "1", "") + fixtureDependency("current", "[2]", ""), fixtureDependencies(fixtureDependency("selected-leaf", "1", "")), []string{"2"}, nil},
		{"intersecting ranges select lower descriptor", fixtureDependency("current", "[1,3)", "") + fixtureDependency("bridge", "1", ""), fixtureDependencies(fixtureDependency("rejected-leaf", "1", "")), []string{"1"}, nil},
		{"original constraint reselects the descriptor", fixtureDependency("current", "[1,3)", "") + fixtureDependency("bridge", "1", ""), relocationXML(`<artifactId>last</artifactId><version>3</version>`), []string{"1"}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixtureProject("app", "1", fixtureDependencies(test.roots))
			models := remoteModels(map[string]string{
				"bridge:1":  fixtureDependencies(fixtureDependency("current", "[1]", "")),
				"old:1":     relocationXML(`<artifactId>current</artifactId>`),
				"current:1": fixtureDependencies(fixtureDependency("retained-leaf", "1", "")), "current:2": test.current2,
				"last:3":          fixtureDependencies(fixtureDependency("final-leaf", "1", "")),
				"retained-leaf:1": "", "selected-leaf:1": "", "rejected-leaf:1": "", "final-leaf:1": "",
			})
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{})
			if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "current"), test.wantCurrent) || !reflect.DeepEqual(resolvedVersions(result.Document, "last"), test.wantLast) {
				t.Fatalf("canonical result: status=%s edges=%v diagnostics=%+v", result.Status, resolvedEdges(result.Document), result.AllDiagnostics())
			}
			for _, issue := range result.AllDiagnostics() {
				if issue.Incomplete() {
					t.Fatalf("unexpected partial result: %+v", issue)
				}
			}
			requireRelocationResolutions(t, result.Document)
			for _, value := range inventory.DeclarationResolutions(result.Document) {
				if value.Conflict {
					t.Fatalf("query disagrees with selected descriptor: %+v", value)
				}
			}
			if len(resolvedVersions(result.Document, "rejected-leaf")) != 0 || len(resolvedVersions(result.Document, "old")) != 0 {
				t.Fatalf("stale closure: %v", resolvedEdges(result.Document))
			}
		})
	}
}

func TestRelocationConflictingRangesRetainIndependentFacts(t *testing.T) {
	for _, name := range []string{"ordinary", "relocated"} {
		t.Run(name, func(t *testing.T) {
			alias := ""
			if name == "relocated" {
				alias = fixtureDependency("old", "1", "")
			}
			root := fixtureProject("app", "1", fixtureDependencies(alias+fixtureDependency("left", "1", "")+fixtureDependency("right", "1", "")+fixtureDependency("known", "1", "")))
			models := remoteModels(map[string]string{
				"old:1":     relocationXML(`<artifactId>current</artifactId>`),
				"left:1":    fixtureDependencies(fixtureDependency("current", "[1]", "")),
				"right:1":   fixtureDependencies(fixtureDependency("current", "[2]", "")),
				"current:1": fixtureDependencies(fixtureDependency("unconfirmed-one", "1", "")),
				"current:2": fixtureDependencies(fixtureDependency("unconfirmed-two", "1", "")),
				"known:1":   "", "unconfirmed-one:1": "", "unconfirmed-two:1": "",
			})
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{})
			if result.Status != inventory.StatusPartial || len(resolvedVersions(result.Document, "known")) != 1 || !reflect.DeepEqual(resolvedVersions(result.Document, "current"), []string{""}) {
				t.Fatalf("conflict lost partial/independent facts: status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
			}
			for _, component := range result.Document.Components {
				if component.Name == "current" && component.Version != "" || component.Name == "unconfirmed-one" || component.Name == "unconfirmed-two" {
					t.Fatalf("incompatible constraints published an invented closure: %v", resolvedEdges(result.Document))
				}
			}
			gap := false
			for _, issue := range result.AllDiagnostics() {
				gap = gap || issue.Incomplete() && (issue.Code == diagnosticVersionConflict || issue.Code == diagnosticMediationUnstable)
			}
			if !gap {
				t.Fatalf("conflict lost its reason: %+v", result.AllDiagnostics())
			}
			queries := inventory.DeclarationResolutions(result.Document)
			for _, component := range result.Document.Components {
				if component.Name != "current" {
					continue
				}
				for _, declaration := range component.Declarations {
					if query := queries[declaration.ID]; !query.Conflict && query.Version != "" {
						t.Fatalf("unknown graph version became a concrete SDK result: %+v", query)
					}
				}
			}
		})
	}
}

func TestUnstableMediationPreservesOnlyInvariantChoices(t *testing.T) {
	stable := Artifact{Group: "fixture", Name: "stable", Version: "1"}
	one, two := Artifact{Group: "fixture", Name: "current", Version: "1"}, Artifact{Group: "fixture", Name: "last", Version: "2"}
	selected := unstableSelection([]graphSelection{
		{versions: map[string]string{"stable": "1", "changed": "1", "disappeared": "1"}, aliases: map[string]Artifact{"stable": stable, "changed": one, "disappeared": one}},
		{versions: map[string]string{"stable": "1", "changed": "2"}, aliases: map[string]Artifact{"stable": stable, "changed": two}},
	})
	if selected.versions["stable"] != "1" || selected.aliases["stable"] != stable || selected.versions["changed"] != "" || selected.versions["disappeared"] != "" || selected.aliases["changed"].Version != "" || selected.aliases["disappeared"].Version != "" {
		t.Fatalf("unstable choices must not be published as confirmed versions: %+v", selected)
	}
}

func TestRelocationAliasesDoNotJoinDistinctPhysicalVariants(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("old", "1", "")+fixtureDependency("current", "2", `<type>test-jar</type>`)))
	models := remoteModels(map[string]string{
		"old:1": relocationXML(`<artifactId>current</artifactId>`), "current:1": "", "current:2": "",
	})
	result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{})
	if result.Status != inventory.StatusComplete || len(result.Document.Components) != 2 {
		t.Fatalf("physical variants incorrectly mediated together: status=%s components=%+v", result.Status, result.Document.Components)
	}
	want := map[string]bool{"pkg:maven/fixture/current@1": true, "pkg:maven/fixture/current@2?classifier=tests": true}
	for _, component := range result.Document.Components {
		if !want[component.PURL] {
			t.Fatalf("variant lost identity/version: %s", component.PURL)
		}
	}
	requireRelocationResolutions(t, result.Document)
}
