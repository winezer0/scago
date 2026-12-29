package maven

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func managedProfile(id, activation, body string) string {
	return `<profile><id>` + id + `</id><activation>` + activation + `</activation>` + fixtureManagement(body) + `</profile>`
}

func unusedManagedProfiles() string {
	var profiles strings.Builder
	for i := range 20 {
		profiles.WriteString(managedProfile(fmt.Sprintf("flag-%d", i), fmt.Sprintf(`<property><name>env.FLAG_%d</name></property>`, i), fixtureDependency(fmt.Sprintf("unused-%d", i), "2", "")))
	}
	return profiles.String()
}

func TestUnusedConditionalManagementDoesNotExplore(t *testing.T) {
	conditional := `<profiles>` + unusedManagedProfiles() + `</profiles>`
	for _, location := range []string{"project", "parent", "bom", "descriptor"} {
		t.Run(location, func(t *testing.T) {
			body := fixtureDependencies(fixtureDependency("leaf", "1", ""))
			models := map[string]string{"leaf:1": ""}
			switch location {
			case "project":
				body += conditional
			case "parent":
				body += `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>`
				models["parent:1"] = conditional
			case "bom":
				body += fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))
				models["bom:1"] = conditional
			case "descriptor":
				models["leaf:1"] = conditional
			}
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(models), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 1 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1"}) {
				t.Fatalf("unused management explored: status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
			}
		})
	}
}

func TestNecessaryManagementIsNotLimitedByUnusedProfiles(t *testing.T) {
	profiles := `<profiles>` + unusedManagedProfiles() + managedProfile("ci", `<property><name>env.CI</name></property>`, fixtureDependency("leaf", "2", "")) + `</profiles>`
	body := profiles + fixtureManagement(fixtureDependency("leaf", "1", "")) + fixtureDependencies(fixtureDependency("leaf", "", ""))
	result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(map[string]string{"leaf:1": "", "leaf:2": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1", "2"}) {
		t.Fatalf("necessary management coverage lost: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "leaf"), result.AllDiagnostics())
	}
}

func TestConditionalManagementDemandPreservesFallbacks(t *testing.T) {
	const activation = `<property><name>env.CI</name></property>`
	management := fixtureManagement(fixtureDependency("leaf", "1", "")) + `<profiles>` + managedProfile("ci", activation, fixtureDependency("leaf", "2", "")) + `</profiles>`
	for _, location := range []string{"project", "parent", "bom", "descriptor", "transitive"} {
		t.Run(location, func(t *testing.T) {
			models := map[string]string{"leaf:1": "", "leaf:2": ""}
			body := fixtureDependencies(fixtureDependency("leaf", "", ""))
			switch location {
			case "project":
				body += management
			case "parent":
				body += `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>`
				models["parent:1"] = management
			case "bom":
				body += fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))
				models["bom:1"] = management
			case "descriptor":
				body = fixtureDependencies(fixtureDependency("library", "1", ""))
				models["library:1"] = management + fixtureDependencies(fixtureDependency("leaf", "", ""))
			case "transitive":
				body = management + fixtureDependencies(fixtureDependency("library", "1", ""))
				models["library:1"] = fixtureDependencies(fixtureDependency("leaf", "1", ""))
			}
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(models), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1", "2"}) {
				t.Fatalf("conditional management lost: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "leaf"), result.AllDiagnostics())
			}
			for _, component := range result.Document.Components {
				if component.Name != "leaf" {
					continue
				}
				for _, declaration := range component.Declarations {
					if len(declaration.Conditions) != 1 || !strings.Contains(declaration.Conditions[0], "env.CI") {
						t.Fatalf("management condition missing: %+v", declaration)
					}
				}
			}
		})
	}
}

func TestConditionalManagementDefaultSuppression(t *testing.T) {
	profiles := `<profiles>` + managedProfile("default", `<activeByDefault>true</activeByDefault>`, fixtureDependency("leaf", "3", "")) + `<profile><id>ci</id><activation><property><name>env.CI</name></property></activation><build/></profile></profiles>`
	for _, used := range []bool{false, true} {
		t.Run(fmt.Sprint(used), func(t *testing.T) {
			name, graphs, versions := "other", 1, []string{"1"}
			if used {
				name, graphs, versions = "leaf", 2, []string{"1", "3"}
			}
			managed := fixtureDependency("leaf", "1", "")
			if !used {
				managed += fixtureDependency("other", "1", "")
			}
			body := profiles + fixtureManagement(managed) + fixtureDependencies(fixtureDependency(name, "", ""))
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(map[string]string{"leaf:1": "", "leaf:3": "", "other:1": ""}), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != graphs || !reflect.DeepEqual(resolvedVersions(result.Document, name), versions) {
				t.Fatalf("default suppression: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, name), result.AllDiagnostics())
			}
		})
	}
}
