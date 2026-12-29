package maven

import (
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

const propagationValues = `<properties><selected.version>1</selected.version><selected.name>native-one</selected.name><selected.classifier>one</selected.classifier></properties><profiles><profile><id>target</id><activation><os><family>linux</family></os></activation><properties><selected.version>2</selected.version><selected.name>native-two</selected.name><selected.classifier>two</selected.classifier></properties></profile></profiles>`

func TestOmittedDependenciesDoNotDemandConditionalValues(t *testing.T) {
	for _, test := range []struct{ name, fields, management string }{
		{"optional", `<optional>true</optional>`, ""},
		{"test", `<scope>test</scope>`, ""},
		{"provided", `<scope>provided</scope>`, ""},
		{"test with conditional optional", `<scope>test</scope><optional>${selected.version}</optional>`, ""},
		{"managed test", "", fixtureManagement(fixtureDependency("${selected.name}", "${selected.version}", `<classifier>${selected.classifier}</classifier><scope>test</scope>`))},
	} {
		t.Run(test.name, func(t *testing.T) {
			dep := fixtureDependency("${selected.name}", "${selected.version}", `<classifier>${selected.classifier}</classifier>`+test.fields)
			// A managed scope needs its key; use a literal key to isolate that proof.
			if test.management != "" {
				dep = fixtureDependency("leaf", "${selected.version}", "")
				test.management = fixtureManagement(fixtureDependency("leaf", "${selected.version}", `<scope>test</scope>`))
			}
			models := remoteModels(map[string]string{"library:1": propagationValues + test.management + fixtureDependencies(dep)})
			root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
			result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 1 || len(inventory.ForMatching(result.Document).Components) != 1 {
				t.Fatalf("omitted values explored: status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
			}
			if len(result.Document.Declarations) != 1 || result.Document.Declarations[0].Disposition != inventory.DeclarationNotPropagated || result.Document.Declarations[0].Version != "${selected.version}" || len(result.Document.Declarations[0].Evidence) == 0 {
				t.Fatalf("omitted declaration lost: %+v", result.Document.Declarations)
			}
			if test.name == "test with conditional optional" && result.Document.Declarations[0].Optional != nil {
				t.Fatal("unknown optional was published as false")
			}
		})
	}
}

func TestConditionalManagedVariantsOnlyActivateForMatchingConsumers(t *testing.T) {
	for _, test := range []struct{ name, conditional, fallback, consumer string }{
		{"classifier", `<classifier>${selected.classifier}</classifier>`, `<classifier>one</classifier>`, `<classifier>one</classifier>`},
		{"type", `<type>${selected.type}</type>`, `<type>test-jar</type>`, `<type>test-jar</type>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			values := `<properties><selected.classifier>one</selected.classifier><selected.type>test-jar</selected.type></properties><profiles><profile><id>target</id><activation><os><family>linux</family></os></activation><properties><selected.classifier>two</selected.classifier><selected.type>jar</selected.type></properties></profile></profiles>`
			body := values + fixtureManagement(fixtureDependency("leaf", "1", test.conditional)+fixtureDependency("leaf", "3", test.fallback)) + fixtureDependencies(fixtureDependency("leaf", "", test.consumer))
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(map[string]string{"leaf:1": "", "leaf:3": ""}), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1", "3"}) {
				t.Fatalf("managed variant lost: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "leaf"), result.AllDiagnostics())
			}
		})
	}
}

func TestUsedConditionalManagementIdentityRetainsLexicalOwnership(t *testing.T) {
	for _, location := range []string{"project", "bom", "transitive alias"} {
		t.Run(location, func(t *testing.T) {
			fields := `<classifier>one</classifier>`
			if location == "transitive alias" {
				fields = `<type>test-jar</type>`
			}
			managed := fixtureDependency("${selected.name}", "${selected.version}", fields) + fixtureDependency("native-one", "3", fields)
			body := propagationValues + fixtureManagement(managed) + fixtureDependencies(fixtureDependency("native-one", "", fields))
			models := map[string]string{"native-one:1": "", "native-one:3": ""}
			if location == "bom" {
				models["bom:1"] = propagationValues + fixtureManagement(managed)
				body = `<properties><selected.name>wrong-consumer-name</selected.name></properties>` + fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`)) + fixtureDependencies(fixtureDependency("native-one", "", fields))
			}
			if location == "transitive alias" {
				body = propagationValues + fixtureManagement(managed) + fixtureDependencies(fixtureDependency("library", "1", ""))
				models["library:1"] = fixtureDependencies(fixtureDependency("native-one", "3", `<classifier>tests</classifier>`))
			}
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(models), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "native-one"), []string{"1", "3"}) {
				t.Fatalf("conditional key/precedence lost: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "native-one"), result.AllDiagnostics())
			}
		})
	}
}

func TestConditionalInheritedIdentityCanSupplyAnEligibleVersion(t *testing.T) {
	parent := `<properties><selected.name>leaf</selected.name></properties><profiles><profile><id>target</id><activation><os><family>linux</family></os></activation><properties><selected.name>other</selected.name></properties></profile></profiles>` + fixtureDependencies(fixtureDependency("${selected.name}", "2", `<optional>true</optional>`))
	library := `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>` + fixtureManagement(fixtureDependency("leaf", "1", "")) + fixtureDependencies(fixtureDependency("leaf", "", `<optional>false</optional>`))
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
	result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"library:1": library, "parent:1": parent, "leaf:1": "", "leaf:2": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1", "2"}) || len(resolvedVersions(result.Document, "other")) != 0 {
		t.Fatalf("inherited identity was skipped before eligibility: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "leaf"), result.AllDiagnostics())
	}
}

func TestSameConditionalKeySyntaxInDifferentBOMsKeepsBothOwners(t *testing.T) {
	conditional := func(base, active, version string) string {
		return `<properties><selected.name>` + base + `</selected.name></properties><profiles><profile><id>target</id><activation><os><family>linux</family></os></activation><properties><selected.name>` + active + `</selected.name></properties></profile></profiles>` + fixtureManagement(fixtureDependency("${selected.name}", version, ""))
	}
	root := fixtureProject("app", "1", fixtureManagement(fixtureDependency("bom-a", "1", `<type>pom</type><scope>import</scope>`)+fixtureDependency("bom-b", "1", `<type>pom</type><scope>import</scope>`))+fixtureDependencies(fixtureDependency("leaf", "", "")))
	models := remoteModels(map[string]string{"bom-a:1": conditional("unused-a", "leaf", "1"), "bom-b:1": conditional("leaf", "unused-b", "2"), "leaf:1": "", "leaf:2": ""})
	result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1", "2"}) {
		t.Fatalf("independent BOM contexts collapsed: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "leaf"), result.AllDiagnostics())
	}
}

func TestRelocatedDependencyConsumesConditionalManagementIdentity(t *testing.T) {
	body := propagationValues + fixtureManagement(fixtureDependency("${selected.name}", "2", "")) + fixtureDependencies(fixtureDependency("library", "1", ""))
	models := remoteModels(map[string]string{"library:1": fixtureDependencies(fixtureDependency("old", "1", "")), "old:1": relocationXML(`<artifactId>native-one</artifactId>`), "native-one:1": "", "native-one:2": ""})
	result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, models, inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "native-one"), []string{"1", "2"}) {
		t.Fatalf("relocation bypassed conditional management: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "native-one"), result.AllDiagnostics())
	}
}

func TestUnusedConditionalManagementIdentityDoesNotExplore(t *testing.T) {
	managed := fixtureManagement(fixtureDependency("${selected.name}", "${selected.version}", `<classifier>${selected.classifier}</classifier>`))
	for _, location := range []string{"project", "parent", "bom", "descriptor"} {
		t.Run(location, func(t *testing.T) {
			body := fixtureDependencies(fixtureDependency("leaf", "1", ""))
			models := map[string]string{"leaf:1": ""}
			switch location {
			case "project":
				body += propagationValues + managed
			case "parent":
				body += `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>`
				models["parent:1"] = propagationValues + managed
			case "bom":
				body += fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))
				models["bom:1"] = propagationValues + managed
			case "descriptor":
				models["leaf:1"] = propagationValues + managed
			}
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(models), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 1 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1"}) {
				t.Fatalf("unused identity explored: status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
			}
		})
	}
}

func TestPropagationDecisionKeepsConditionalEligibility(t *testing.T) {
	for _, field := range []string{fieldOptional, fieldScope} {
		t.Run(field, func(t *testing.T) {
			base, active := "false", "true"
			if field == fieldScope {
				base, active = scopeCompile, scopeTest
			}
			values := `<properties><eligible>` + base + `</eligible></properties><profiles><profile><id>target</id><activation><os><family>linux</family></os></activation><properties><eligible>` + active + `</eligible></properties></profile></profiles>`
			library := values + fixtureDependencies(fixtureDependency("leaf", "1", "<"+field+">${eligible}</"+field+">"))
			root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
			result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"library:1": library, "leaf:1": ""}), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1"}) {
				t.Fatalf("eligibility branch lost: status=%s graphs=%d", result.Status, len(result.Document.Graphs))
			}
			for _, component := range result.Document.Components {
				if component.Name != "leaf" {
					continue
				}
				for _, declaration := range component.Declarations {
					if len(declaration.Conditions) != 1 || !strings.Contains(declaration.Conditions[0], "linux") {
						t.Fatalf("eligibility condition lost: %+v", declaration)
					}
				}
			}
		})
	}
}

func TestDirectOptionalAndTestDependenciesStillDemandVersions(t *testing.T) {
	for _, fields := range []string{`<optional>true</optional>`, `<scope>test</scope>`} {
		t.Run(fields, func(t *testing.T) {
			root := fixtureProject("app", "1", propagationValues+fixtureDependencies(fixtureDependency("leaf", "${selected.version}", fields)))
			result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"leaf:1": "", "leaf:2": ""}), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1", "2"}) {
				t.Fatalf("direct dependency lost: status=%s versions=%v", result.Status, resolvedVersions(result.Document, "leaf"))
			}
		})
	}
}
