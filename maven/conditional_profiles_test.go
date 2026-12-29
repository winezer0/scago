package maven

import (
	"fmt"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

// Reduced from the published Guava srczip-parent/srczip-lib profiles used by
// Gson and Jackson. Equal component sets are insufficient to erase conditional
// declaration facts, and even non-propagated dependencies can suppress defaults.
func TestFileProfilesPreserveDeclarationsAndDefaultSuppression(t *testing.T) {
	for _, defaults := range []bool{false, true} {
		t.Run(fmt.Sprintf("default=%v", defaults), func(t *testing.T) {
			profiles := ""
			for _, name := range []string{"parent", "lib"} {
				profiles += `<profile><id>src-` + name + `</id><activation><file><exists>${java.home}/` + name + `/src.zip</exists></file></activation>` + fixtureDependencies(fixtureDependency("src-"+name, "999", `<scope>system</scope><optional>true</optional>`)) + `</profile>`
			}
			if defaults {
				profiles += `<profile><id>fallback</id><activation><activeByDefault>true</activeByDefault></activation>` + fixtureDependencies(fixtureDependency("fallback", "1", "")) + `</profile>`
			}
			root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
			result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"library:1": `<profiles>` + profiles + `</profiles>`, "fallback:1": ""}), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete {
				t.Fatalf("conditional exploration lost coverage: %+v", result.AllDiagnostics())
			}
			scenarios := map[string]bool{}
			for _, node := range result.Document.Nodes {
				scenarios[node.Context[contextScenario]] = true
			}
			if len(scenarios) != 4 {
				t.Fatalf("file hypotheses were discarded: %+v", scenarios)
			}
			declarations := map[string]int{}
			for _, declaration := range result.Document.Declarations {
				for _, name := range []string{"parent", "lib"} {
					if !strings.Contains(declaration.SubjectPURL, "/src-"+name) {
						continue
					}
					condition := declaration.Context[contextScenario]
					if declaration.Disposition != inventory.DeclarationNotPropagated || len(declaration.Conditions) != 1 || declaration.Conditions[0] != condition || declaration.OwnerPURL != "pkg:maven/fixture/library@1" || len(declaration.Evidence) != 1 || !strings.Contains(declaration.Evidence[0].NodeID, "profiles/src-"+name) {
						t.Fatalf("conditional omitted declaration lost: %+v", declaration)
					}
					positive := `target=["file","fixture:library:1","${java.home}/` + name + `/src.zip",""]`
					if !strings.Contains(condition, positive) || strings.Contains(condition, "!("+positive+")") {
						t.Fatalf("declaration bound to inactive hypothesis: %+v", declaration)
					}
					declarations[name]++
				}
			}
			if declarations["parent"] != 2 || declarations["lib"] != 2 {
				t.Fatalf("conditional source facts missing: %+v", declarations)
			}
			wantComponents := 1
			if defaults {
				wantComponents++
			}
			if len(result.Document.Components) != wantComponents {
				t.Fatalf("system/optional dependency propagated: %+v", result.Document.Components)
			}
			fallbackID := ""
			for _, component := range result.Document.Components {
				if component.Name == "fallback" {
					fallbackID = component.ID
				}
			}
			for _, node := range result.Document.Nodes {
				if fallbackID == "" || node.ComponentID != fallbackID {
					continue
				}
				condition := node.Context[contextScenario]
				if !strings.Contains(condition, `!(target=["file","fixture:library:1","${java.home}/parent/src.zip",""])`) || !strings.Contains(condition, `!(target=["file","fixture:library:1","${java.home}/lib/src.zip",""])`) {
					t.Fatalf("non-propagating profile failed to suppress default: %+v", node)
				}
			}
		})
	}
}
