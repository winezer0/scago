package maven

import (
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
)

// Ported from OpenSCA opensca/sca/java/effective_graph_test.go and MurphySec
// module/maven/effective_graph_test.go. The native assertions checked Maven
// 3.9.11: only the selected occurrence supplies descendants and exclusions.
func TestResolveEffectiveGraphExclusionMediation(t *testing.T) {
	exclude := `<exclusions><exclusion><groupId>fixture</groupId><artifactId>leaf</artifactId></exclusion></exclusions>`
	for _, test := range []struct {
		name, roots string
		wantLeaf    bool
	}{
		{"direct excluded first", fixtureDependency("shared", "1", exclude) + fixtureDependency("open", "1", ""), false},
		{"direct excluded last", fixtureDependency("open", "1", "") + fixtureDependency("shared", "1", exclude), false},
		{"same depth excluded first", fixtureDependency("restricted", "1", "") + fixtureDependency("open", "1", ""), false},
		{"same depth open first", fixtureDependency("open", "1", "") + fixtureDependency("restricted", "1", ""), true},
		{"test first scope promoted", fixtureDependency("restricted", "1", `<scope>test</scope>`) + fixtureDependency("open", "1", ""), false},
		{"unexcluded control", fixtureDependency("shared", "1", "") + fixtureDependency("open", "1", ""), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := resolveFixture(t, fixtureDependencies(test.roots), map[string]string{"restricted:1": fixtureDependencies(fixtureDependency("shared", "1", exclude)), "open:1": fixtureDependencies(fixtureDependency("shared", "1", "")), "shared:1": fixtureDependencies(fixtureDependency("leaf", "1", "")), "leaf:1": ""})
			if result.Status != inventory.StatusComplete || (len(resolvedVersions(result.Document, "leaf")) > 0) != test.wantLeaf {
				t.Fatalf("leaf=%v diagnostics=%+v edges=%v", resolvedVersions(result.Document, "leaf"), result.Document.Diagnostics, resolvedEdges(result.Document))
			}
		})
	}
}

func TestResolveEffectiveGraphHardRangeSelectsExpansionOccurrence(t *testing.T) {
	exclude := `<exclusions><exclusion><groupId>fixture</groupId><artifactId>leaf</artifactId></exclusion></exclusions>`
	for _, test := range []struct {
		name, directVersion, directExtra, transitiveExtra string
		wantLeaf                                          bool
	}{
		{"rejected direct exclusion", "1", exclude, "", true},
		{"selected transitive exclusion", "1", "", exclude, false},
		{"compatible direct range", "[1,2]", exclude, "", false},
		{"rejected direct test scope", "1", exclude + `<scope>test</scope>`, "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := resolveFixture(t, fixtureDependencies(fixtureDependency("shared", test.directVersion, test.directExtra)+fixtureDependency("parent", "1", "")), map[string]string{"parent:1": fixtureDependencies(fixtureDependency("shared", "[2]", test.transitiveExtra)), "shared:1": "", "shared:2": fixtureDependencies(fixtureDependency("leaf", "1", "")), "leaf:1": ""})
			if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "shared"), []string{"2"}) || (len(resolvedVersions(result.Document, "leaf")) > 0) != test.wantLeaf {
				t.Fatalf("result=%+v edges=%v", result, resolvedEdges(result.Document))
			}
			if test.name == "rejected direct test scope" {
				for _, component := range result.Document.Components {
					if (component.Name == "shared" || component.Name == "leaf") && component.Scope != inventory.ScopeDevelopment {
						t.Fatalf("scope lost:%+v", component)
					}
				}
			}
		})
	}
}

func TestResolveEffectiveGraphDropsOmittedConstraintsAndDiagnostics(t *testing.T) {
	exclude := `<exclusions><exclusion><groupId>fixture</groupId><artifactId>leaf</artifactId></exclusion><exclusion><groupId>fixture</groupId><artifactId>missing</artifactId></exclusion></exclusions>`
	result := resolveFixture(t, fixtureDependencies(fixtureDependency("shared", "1", exclude)+fixtureDependency("open", "1", "")+fixtureDependency("leaf", "1", "")), map[string]string{"shared:1": fixtureDependencies(fixtureDependency("leaf", "[3]", "") + fixtureDependency("missing", "1", "")), "open:1": fixtureDependencies(fixtureDependency("shared", "1", "")), "leaf:1": ""})
	if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1"}) || len(result.Document.Diagnostics) != 0 {
		t.Fatalf("omitted constraints leaked:%+v", result)
	}
}

func TestResolveSharedProductionDescendantsAndOptionalEvidence(t *testing.T) {
	models := map[string]string{"tests:1": fixtureDependencies(fixtureDependency("shared", "1", "")), "prod:1": fixtureDependencies(fixtureDependency("shared", "1", "") + fixtureDependency("optional", "1", `<optional>true</optional>`)), "shared:1": fixtureDependencies(fixtureDependency("leaf", "1", "")), "leaf:1": ""}
	result := resolveFixture(t, fixtureDependencies(fixtureDependency("tests", "1", `<scope>test</scope>`)+fixtureDependency("prod", "1", "")), models)
	if result.Status != inventory.StatusComplete {
		t.Fatalf("result=%+v", result)
	}
	for _, component := range result.Document.Components {
		if (component.Name == "shared" || component.Name == "leaf") && component.Scope == inventory.ScopeDevelopment {
			t.Fatalf("production descendant lost:%+v", component)
		}
	}
	if len(resolvedVersions(result.Document, "optional")) != 0 || len(result.Document.Declarations) != 1 || result.Document.Declarations[0].Reason != inventory.ReasonExternalOptional {
		t.Fatalf("optional evidence=%+v", result.Document.Declarations)
	}
	// Optional is standalone evidence; the five effective edges include both
	// incoming shared references and a single shared -> leaf relationship.
	if len(resolvedEdges(result.Document)) != 5 {
		t.Fatalf("shared graph lost incoming references:%v", resolvedEdges(result.Document))
	}
}
