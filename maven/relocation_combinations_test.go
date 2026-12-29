package maven

import (
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestRelocationWinnerExclusionsAndFirstDirectScope(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		name := "old test declaration first"
		wantScope := scopeTest
		old := fixtureDependency("old", "1", `<scope>test</scope><exclusions><exclusion><groupId>fixture</groupId><artifactId>kept</artifactId></exclusion></exclusions>`)
		current := fixtureDependency("current", "2", `<scope>runtime</scope><exclusions><exclusion><groupId>fixture</groupId><artifactId>excluded</artifactId></exclusion></exclusions>`)
		roots := old + current
		if reverse {
			name, roots, wantScope = "new runtime declaration first", current+old, scopeRuntime
		}
		t.Run(name, func(t *testing.T) {
			models := remoteModels(map[string]string{
				"old:1":     relocationXML(`<artifactId>current</artifactId>`),
				"current:1": fixtureDependencies(fixtureDependency("stale", "1", "")),
				"current:2": fixtureDependencies(fixtureDependency("kept", "1", "") + fixtureDependency("excluded", "1", "")),
				"kept:1":    "", "excluded:1": "", "stale:1": "",
			})
			result := resolveComplexOptions(t, map[string]string{"pom.xml": fixtureProject("app", "1", fixtureDependencies(roots))}, models, ResolveOptions{})
			if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "current"), []string{"2"}) || len(resolvedVersions(result.Document, "kept")) != 1 || len(resolvedVersions(result.Document, "excluded")) != 0 || len(resolvedVersions(result.Document, "stale")) != 0 {
				t.Fatalf("winner's exclusions/closure lost: status=%s edges=%v diagnostics=%+v", result.Status, resolvedEdges(result.Document), result.AllDiagnostics())
			}
			for _, node := range result.Document.Nodes {
				if !node.Project && node.Context[contextScope] != wantScope {
					t.Fatalf("first direct scope did not propagate: %+v want=%s", node, wantScope)
				}
			}
			requireRelocationResolutions(t, result.Document)
		})
	}
}

func TestInheritedBOMProfileAndRelocationStayModuleLocal(t *testing.T) {
	parent := fixtureProject("parent", "1", `<packaging>pom</packaging><modules><module>one</module><module>two</module></modules><properties><selected>[2]</selected></properties>`+fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))+`<profiles><profile><id>disabled</id><activation><jdk>[21,)</jdk></activation><modules><module>inactive</module></modules></profile></profiles>`)
	child := func(name, extra string) string {
		return `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>` + name + `</artifactId>` + extra + fixtureDependencies(fixtureDependency("bridge", "1", "")) + `</project>`
	}
	files := map[string]string{
		"pom.xml":          parent,
		"one/pom.xml":      child("one", ""),
		"two/pom.xml":      child("two", `<profiles><profile><id>jdk17</id><activation><jdk>[17,18)</jdk></activation><properties><selected>[3]</selected></properties>`+fixtureManagement(fixtureDependency("current", "${selected}", ""))+`</profile></profiles>`),
		"inactive/pom.xml": fixtureProject("inactive", "1", fixtureDependencies(fixtureDependency("unavailable", "1", ""))),
	}
	models := remoteModels(map[string]string{
		"bom:1":     `<properties><selected>[2]</selected></properties>` + fixtureManagement(fixtureDependency("current", "${selected}", "")),
		"bridge:1":  fixtureDependencies(fixtureDependency("old", "1", "")),
		"old:1":     relocationXML(`<artifactId>current</artifactId>`),
		"current:1": "", "current:2": fixtureDependencies(fixtureDependency("leaf-two", "1", "")),
		"current:3": fixtureDependencies(fixtureDependency("leaf-three", "1", "")), "leaf-two:1": "", "leaf-three:1": "",
	})
	// A BOM interpolates its own properties rather than the importing child's.
	result := resolveComplexOptions(t, files, models, ResolveOptions{Workspace: true, Environment: inventory.MavenEnvironment{JDK: "17"}})
	if result.Status != inventory.StatusComplete || len(result.Document.ProjectComponents) != 3 || len(resolvedVersions(result.Document, "unavailable")) != 0 {
		t.Fatalf("activation/management result=%s projects=%d diagnostics=%+v", result.Status, len(result.Document.ProjectComponents), result.AllDiagnostics())
	}
	components := map[string]inventory.Component{}
	for _, component := range result.Document.Components {
		components[component.ID] = component
	}
	seen := map[string]string{}
	for _, node := range result.Document.Nodes {
		component := components[node.ComponentID]
		if component.Name == "current" {
			seen[node.Context[contextModule]] = component.Version
		}
	}
	if !reflect.DeepEqual(seen, map[string]string{"one/pom.xml": "2", "two/pom.xml": "3"}) {
		t.Fatalf("module/profile choices contaminated each other: %+v", seen)
	}
	for _, value := range inventory.DeclarationResolutions(result.Document) {
		if value.Conflict || value.Version == "" {
			t.Fatalf("management/alias decisions disagree: %+v", value)
		}
	}
}
