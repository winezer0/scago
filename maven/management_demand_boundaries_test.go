package maven

import (
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestManagementDemandFindsMissingVersionsAndVariantAliases(t *testing.T) {
	for _, alias := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing fallback", true: "resolver alias"}[alias], func(t *testing.T) {
			managed, declaration := "", ""
			dependency := fixtureDependencies(fixtureDependency("leaf", "", ""))
			models := map[string]string{"leaf:2": ""}
			if alias {
				managed = `<type>test-jar</type>`
				declaration = `<type>jar</type><classifier>tests</classifier>`
				dependency = fixtureDependencies(fixtureDependency("library", "1", ""))
				models["library:1"] = fixtureDependencies(fixtureDependency("leaf", "1", declaration))
				models["leaf:1"] = ""
			}
			body := `<profiles>` + managedProfile("ci", `<property><name>env.CI</name></property>`, fixtureDependency("leaf", "2", managed)) + `</profiles>` + dependency
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(models), inventory.MavenEnvironment{JDK: "17"})
			wantStatus := inventory.StatusPartial
			if alias {
				wantStatus = inventory.StatusComplete
			}
			if result.Status != wantStatus || len(result.Document.Graphs) != 2 || !strings.Contains(strings.Join(resolvedVersions(result.Document, "leaf"), ","), "2") {
				t.Fatalf("management gap/alias lost: status=%s graphs=%d versions=%v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "leaf"))
			}
		})
	}
}

func TestManagementDemandPreservesScopeAndExclusions(t *testing.T) {
	for _, test := range []struct{ name, fields string }{
		{"scope", `<scope>test</scope>`},
		{"exclusion", `<exclusions><exclusion><groupId>fixture</groupId><artifactId>leaf</artifactId></exclusion></exclusions>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := `<profiles>` + managedProfile("ci", `<property><name>env.CI</name></property>`, fixtureDependency("library", "1", test.fields)) + `</profiles>` + fixtureDependencies(fixtureDependency("library", "1", ""))
			models := remoteModels(map[string]string{"library:1": fixtureDependencies(fixtureDependency("leaf", "1", "")), "leaf:1": ""})
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, models, inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1"}) {
				t.Fatalf("management fields lost: %s %+v", result.Status, result.AllDiagnostics())
			}
			conditional := false
			for _, component := range result.Document.Components {
				for _, declaration := range component.Declarations {
					if test.name == "scope" && component.Name == "library" && declaration.EffectiveScope == scopeTest {
						conditional = true
					}
				}
			}
			for _, declaration := range result.Document.Declarations {
				if test.name == "exclusion" && strings.HasPrefix(declaration.SubjectPURL, "pkg:maven/fixture/leaf?") && declaration.Reason == reasonExcluded && declaration.Version == "1" {
					conditional = true
				}
			}
			if !conditional {
				t.Fatalf("conditional management effect missing: %+v", result.Document.Declarations)
			}
		})
	}
}

func TestManagementDemandKeepsDynamicKeysAndImportsConservative(t *testing.T) {
	for _, test := range []struct{ name, dependency string }{
		{"dynamic identity", fixtureDependency("${selected}", "2", "")},
		{"import", fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`)},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := `<properties><selected>leaf</selected></properties><profiles>` + managedProfile("ci", `<property><name>env.CI</name></property>`, test.dependency) + `</profiles>` + fixtureManagement(fixtureDependency("leaf", "1", "")) + fixtureDependencies(fixtureDependency("leaf", "", ""))
			models := remoteModels(map[string]string{"bom:1": fixtureManagement(fixtureDependency("other", "3", "")), "leaf:1": "", "leaf:2": ""})
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, models, inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 {
				t.Fatalf("unsafe management was skipped: status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
			}
		})
	}
}

func TestExplicitVersionDoesNotConsumeConditionalManagementVersion(t *testing.T) {
	body := `<profiles>` + managedProfile("ci", `<property><name>env.CI</name></property>`, fixtureDependency("leaf", "2", "")) + `</profiles>` + fixtureDependencies(fixtureDependency("leaf", "1", ""))
	result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(map[string]string{"leaf:1": "", "leaf:2": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 1 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1"}) {
		t.Fatalf("unused management field explored: status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
	}
}

func TestManagementDemandRespectsChildAndImportPrecedence(t *testing.T) {
	for _, location := range []string{"parent", "bom", "parent bom"} {
		t.Run(location, func(t *testing.T) {
			conditional := `<profiles>` + managedProfile("ci", `<property><name>env.CI</name></property>`, fixtureDependency("leaf", "2", "")) + `</profiles>`
			models := map[string]string{"leaf:3": ""}
			managed := fixtureDependency("leaf", "3", "")
			body := fixtureDependencies(fixtureDependency("leaf", "", ""))
			if location == "parent" || location == "parent bom" {
				body += `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>`
				models["parent:1"] = conditional
			}
			if location == "bom" {
				managed += fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`)
				models["bom:1"] = conditional
			}
			if location == "parent bom" {
				models["parent:1"] = fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))
				models["bom:1"] = conditional
			}
			body += fixtureManagement(managed)
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(models), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 1 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"3"}) {
				t.Fatalf("shadowed management explored: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "leaf"), result.AllDiagnostics())
			}
		})
	}
}
