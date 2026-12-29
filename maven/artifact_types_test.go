package maven

import (
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestResolverVariantsShareArtifactIdentity(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("target", "1", `<type>test-jar</type>`)+fixtureDependency("target", "2", `<type>jar</type><classifier>tests</classifier>`)))
	result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"target:1": "", "target:2": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.Components) != 1 || len(result.Document.Nodes) != 2 {
		t.Fatalf("variant alias was duplicated: %+v", result)
	}
	component := result.Document.Components[0]
	if component.Version != "1" || component.PURL != "pkg:maven/fixture/target@1?classifier=tests" || len(component.Declarations) != 2 {
		t.Fatalf("artifact nearest/first identity changed: %+v", component)
	}
	declared := map[string]bool{}
	for _, declaration := range component.Declarations {
		declared[declaration.Context[contextDeclaredType]] = true
		if declaration.Context[contextArtifactExtension] != typeJar {
			t.Fatal("physical extension evidence lost")
		}
	}
	if !declared[typeTestJar] || !declared[typeJar] {
		t.Fatal("original model types were overwritten")
	}
}

func TestRootManagementUsesPhysicalVariantAfterModelInjection(t *testing.T) {
	root := fixtureProject("app", "1", fixtureManagement(fixtureDependency("target", "3", `<type>test-jar</type>`))+fixtureDependencies(fixtureDependency("library", "1", "")))
	models := remoteModels(map[string]string{"library:1": fixtureDependencies(fixtureDependency("target", "1", `<classifier>tests</classifier>`)), "target:3": ""})
	result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete {
		t.Fatalf("management alias unresolved: %+v", result.AllDiagnostics())
	}
	found := false
	for _, component := range result.Document.Components {
		found = found || component.PURL == "pkg:maven/fixture/target@3?classifier=tests"
	}
	if !found {
		t.Fatalf("root management did not match artifact identity: %+v", result.Document.Components)
	}
}

func TestArtifactHandlersRemainProjectScoped(t *testing.T) {
	proof := sourceReference("extension.jar", "verified", inventory.Origin{})
	model := moduleContext{artifactTypes: map[string]artifactType{typeBundle: {extension: typeJar, evidence: []inventory.Reference{proof}}}}
	dep := Dependency{Type: Field{Value: typeBundle}}
	converted, evidence := model.artifactDependency(dep)
	if text(converted.Type) != typeJar || text(converted.Classifier) != "" || len(evidence) != 1 || text(dep.Type) != typeBundle {
		t.Fatal("bundle handler or input ownership changed")
	}
	other, evidence := (&moduleContext{}).artifactDependency(dep)
	if text(other.Type) != typeBundle || len(evidence) != 0 {
		t.Fatal("a different module borrowed the extension handler")
	}
	for _, tc := range []struct{ typ, classifier string }{{typeTestJar, classifierTests}, {typeJavaSource, classifierSources}, {typeJavadoc, classifierJavadoc}, {typeEJBClient, classifierClient}, {typeEJB, ""}, {typeMavenPlugin, ""}} {
		t.Run(tc.typ, func(t *testing.T) {
			value, _ := model.artifactDependency(Dependency{Type: Field{Value: tc.typ}})
			if text(value.Type) != typeJar || text(value.Classifier) != tc.classifier {
				t.Fatalf("handler=%+v", value)
			}
			value, _ = model.artifactDependency(Dependency{Type: Field{Value: tc.typ}, Classifier: Field{Value: "explicit"}})
			if text(value.Classifier) != "explicit" {
				t.Fatal("explicit classifier overwritten")
			}
		})
	}
}

func TestManagementAliasesFillVersionAndCombineExclusions(t *testing.T) {
	first := fixtureDependency("target", "", `<type>test-jar</type><exclusions><exclusion><groupId>fixture</groupId><artifactId>a</artifactId></exclusion></exclusions>`)
	second := fixtureDependency("target", "3", `<classifier>tests</classifier><exclusions><exclusion><groupId>fixture</groupId><artifactId>b</artifactId></exclusion></exclusions>`)
	root := fixtureProject("app", "1", fixtureManagement(first+second)+fixtureDependencies(fixtureDependency("library", "1", "")))
	models := remoteModels(map[string]string{
		"library:1": fixtureDependencies(fixtureDependency("target", "1", `<classifier>tests</classifier>`)),
		"target:3":  fixtureDependencies(fixtureDependency("a", "1", "") + fixtureDependency("b", "1", "") + fixtureDependency("c", "1", "")),
		"c:1":       "",
	})
	result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(resolvedVersions(result.Document, "a")) != 0 || len(resolvedVersions(result.Document, "b")) != 0 || len(resolvedVersions(result.Document, "c")) != 1 {
		t.Fatalf("alias management lost a version or exclusion: %+v", result)
	}
	for _, decision := range result.Document.Decisions {
		if decision.Original == "1" && decision.Effective == "3" && len(decision.Evidence) == 3 {
			return
		}
	}
	t.Fatalf("merged alias management source evidence missing: %+v", result.Document.Decisions)
}
