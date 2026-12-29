package maven

import (
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestConditionalManagementRetainsSelectedClosures(t *testing.T) {
	const properties = `<properties><chosen>2</chosen></properties><profiles><profile><id>ci</id><activation><property><name>env.CI</name></property></activation><properties><chosen>3</chosen></properties></profile></profiles>`
	for _, test := range []struct {
		name, management, bridge, selected string
	}{
		{"transitive override", fixtureDependency("leaf", "${chosen}", ""), fixtureDependency("leaf", "1", ""), "leaf"},
		{"relocation target", fixtureDependency("current", "${chosen}", ""), fixtureDependency("old", "1", ""), "current"},
		{"imported BOM version", fixtureDependency("bom", "${chosen}", `<type>pom</type><scope>import</scope>`), fixtureDependency("leaf", "1", ""), "leaf"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixtureProject("app", "1", properties+fixtureManagement(test.management)+fixtureDependencies(fixtureDependency("bridge", "1", "")))
			models := remoteModels(map[string]string{
				"bridge:1":  fixtureDependencies(test.bridge),
				"old:1":     relocationXML(`<artifactId>current</artifactId>`),
				"current:1": "",
				"bom:2":     fixtureManagement(fixtureDependency("leaf", "2", "")),
				"bom:3":     fixtureManagement(fixtureDependency("leaf", "3", "")),
				"leaf:2":    fixtureDependencies(fixtureDependency("two", "1", "")),
				"leaf:3":    fixtureDependencies(fixtureDependency("three", "1", "")),
				"current:2": fixtureDependencies(fixtureDependency("two", "1", "")),
				"current:3": fixtureDependencies(fixtureDependency("three", "1", "")),
				"two:1":     "", "three:1": "",
			})
			result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, test.selected), []string{"2", "3"}) {
				t.Fatalf("conditional management lost: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, test.selected), result.AllDiagnostics())
			}
			if len(resolvedVersions(result.Document, "two")) != 1 || len(resolvedVersions(result.Document, "three")) != 1 {
				t.Fatal("selected version's transitive closure lost")
			}
			for _, node := range result.Document.Nodes {
				if !node.Project && node.Context[contextScenario] == "" {
					t.Fatalf("conditional path has no scenario: %+v", node)
				}
			}
		})
	}
}

func TestConditionalAliasManagementRetainsFirstNonemptyVersion(t *testing.T) {
	properties := `<properties><chosen></chosen></properties><profiles><profile><id>ci</id><activation><property><name>env.CI</name></property></activation><properties><chosen>3</chosen></properties></profile></profiles>`
	managed := fixtureDependency("leaf", "${chosen}", `<type>test-jar</type>`) + fixtureDependency("leaf", "2", `<type>jar</type><classifier>tests</classifier>`)
	root := fixtureProject("app", "1", properties+fixtureManagement(managed)+fixtureDependencies(fixtureDependency("bridge", "1", "")))
	models := remoteModels(map[string]string{"bridge:1": fixtureDependencies(fixtureDependency("leaf", "1", `<classifier>tests</classifier>`)), "leaf:2": "", "leaf:3": ""})
	result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{})
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"2", "3"}) {
		t.Fatalf("alias fallback lost conditional versions: status=%s versions=%v diagnostics=%+v", result.Status, resolvedVersions(result.Document, "leaf"), result.AllDiagnostics())
	}
}

func TestDeferredManagementUsesOSSessionOnlyWhenConsumed(t *testing.T) {
	for _, test := range []struct {
		name                  string
		imported, used, known bool
	}{
		{"selected management", false, true, true},
		{"selected imported management", true, true, true},
		{"missing selected fact", false, true, false},
		{"explicit direct version", false, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			managed := fixtureManagement(fixtureDependency("leaf", "${chosen}", ""))
			definition := `<properties><chosen>${os.detected.name}</chosen></properties>`
			body := definition + managed
			models := map[string]string{"bridge:1": fixtureDependencies(fixtureDependency("leaf", "1", "")), "leaf:linux": "", "leaf:1": ""}
			if test.imported {
				models["bom:1"] = definition + managed
				body = `<properties><chosen>wrong-importer-value</chosen></properties>` + fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))
			}
			dep := fixtureDependency("bridge", "1", "")
			want, status := []string{"linux"}, inventory.StatusComplete
			if !test.used {
				dep, want = fixtureDependency("leaf", "1", ""), []string{"1"}
			} else if !test.known {
				want, status = []string{""}, inventory.StatusPartial
			}
			environment := inventory.MavenEnvironment{}
			if test.known {
				environment.OS = inventory.MavenOS{Name: "Linux", Arch: "amd64"}
			}
			root := fixtureProject("app", "1", osExtensionFixture+body+fixtureDependencies(dep))
			result, trace := resolveOSFixture(t, map[string]string{"pom.xml": root}, models, environment)
			if result.Status != status || !trace.boundariesComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), want) {
				t.Fatalf("deferred session version: status=%s versions=%v diagnostics=%+v", result.Status, resolvedVersions(result.Document, "leaf"), result.AllDiagnostics())
			}
		})
	}
}
