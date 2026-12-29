package maven

import (
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestPropertyEvidenceFollowsSelectedDefinitions(t *testing.T) {
	parent := fixtureProject("parent", "1", `<properties><lib.version>${base}</lib.version><base>2</base></properties>`)
	dependency := fixtureDependencies(fixtureDependency("library", "${lib.version}", ""))
	for _, tc := range []struct {
		name, body, version, path, node string
		environment                     inventory.MavenEnvironment
	}{
		{"inherited nested", "", "2", "parent.xml", "properties/base", inventory.MavenEnvironment{JDK: "17"}},
		{"child override", `<properties><lib.version>3</lib.version></properties>`, "3", "pom.xml", "properties/lib.version", inventory.MavenEnvironment{JDK: "17"}},
		{"active profile", `<profiles><profile><id>chosen</id><properties><lib.version>3</lib.version></properties></profile></profiles>`, "3", "pom.xml", "profiles/chosen/properties/lib.version", inventory.MavenEnvironment{JDK: "17", Profiles: []string{"chosen"}}},
		{"inactive profile", `<profiles><profile><id>unused</id><properties><lib.version>3</lib.version></properties></profile></profiles>`, "2", "parent.xml", "properties/base", inventory.MavenEnvironment{JDK: "17"}},
		{"user override", "", "3", inventory.FlagMavenEnvironment, userPropertyPrefix + "lib.version", inventory.MavenEnvironment{JDK: "17", Properties: map[string]string{"lib.version": "3"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", parentDeclaration("parent", "parent.xml")+tc.body+dependency), "parent.xml": parent}, remoteModels(map[string]string{"library:2": "", "library:3": ""}), tc.environment)
			if result.Status != inventory.StatusComplete || len(result.Document.Components) != 1 || result.Document.Components[0].Version != tc.version {
				t.Fatalf("wrong interpolation: %+v", result)
			}
			component := result.Document.Components[0]
			if component.Declarations[0].Version != "${lib.version}" || !hasPropertyReference(component.Declarations[0].Evidence, tc.path, tc.node) {
				t.Fatal("declaration lost original expression/property definition")
			}
			if len(result.Document.Decisions) != 1 || !hasPropertyReference(result.Document.Decisions[0].Evidence, tc.path, tc.node) {
				t.Fatal("version decision lost property definition")
			}
			if tc.version == "3" && hasPropertyReference(component.Declarations[0].Evidence, "parent.xml", "properties/base") {
				t.Fatal("unused parent value was reported as a selected definition")
			}
		})
	}
}

func TestBOMAndTransitiveManagementKeepPropertyEvidence(t *testing.T) {
	root := fixtureProject("app", "1", fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))+fixtureDependencies(fixtureDependency("bridge", "1", "")))
	models := remoteModels(map[string]string{
		"bom:1":    `<properties><managed.version>3</managed.version></properties>` + fixtureManagement(fixtureDependency("library", "${managed.version}", "")),
		"bridge:1": fixtureDependencies(fixtureDependency("library", "1", "")), "library:3": "",
	})
	result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete {
		t.Fatalf("unexpected gaps: %+v", result.AllDiagnostics())
	}
	found := false
	for _, component := range result.Document.Components {
		if component.Name != "library" {
			continue
		}
		found = true
		if component.Version != "3" || !hasPropertyReference(component.Declarations[0].Evidence, "fixture:bom:1", "properties/managed.version") {
			t.Fatalf("BOM definition lost: %+v", component)
		}
	}
	if !found {
		t.Fatal("transitive component missing")
	}
}

func hasPropertyReference(evidence []inventory.Reference, path, node string) bool {
	for _, reference := range evidence {
		if reference.Location != nil && reference.Location.Path == path && reference.NodeID == node && reference.InputSnapshot != "" {
			return true
		}
	}
	return false
}
