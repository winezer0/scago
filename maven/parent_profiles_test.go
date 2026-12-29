package maven

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func localProfileBody(level string) string {
	return fmt.Sprintf(`<profiles><profile><id>fallback</id><activation><activeByDefault>true</activeByDefault></activation><properties><%[1]s.version>1</%[1]s.version></properties></profile><profile><id>same</id><activation><property><name>stage</name><value>%[1]s</value></property></activation><properties><%[1]s.version>2</%[1]s.version></properties><modules><module>must-not-inherit.xml</module></modules></profile></profiles>`, level)
}

func parentDeclaration(name, relative string) string {
	return `<parent><groupId>fixture</groupId><artifactId>` + name + `</artifactId><version>1</version><relativePath>` + relative + `</relativePath></parent>`
}

// Retain MurphySec module_profiles_test.go's local-activation rule across a
// three-level inheritance chain. Aggregation alone never transfers a profile.
func TestParentChainProfilesActivateLocallyBeforeInheritance(t *testing.T) {
	for _, stage := range []string{"none", "child", "parent", "grand"} {
		t.Run(stage, func(t *testing.T) {
			leaf := func(level string) string {
				return fixtureDependencies(fixtureDependency(level+"-leaf", "${"+level+".version}", ""))
			}
			// The child's selected profile has no modules. Parent/grandparent
			// modules must remain local even when their profiles are selected.
			childProfiles := localProfileBody("child")
			childProfiles = strings.ReplaceAll(childProfiles, `<modules><module>must-not-inherit.xml</module></modules>`, "")
			files := map[string]string{
				"app/pom.xml": `<project>` + parentDeclaration("parent", "../parent.xml") + `<artifactId>child</artifactId>` + childProfiles + leaf("child") + `</project>`,
				"parent.xml":  `<project>` + parentDeclaration("grand", "grand.xml") + `<artifactId>parent</artifactId>` + localProfileBody("parent") + leaf("parent") + `</project>`,
				"grand.xml":   fixtureProject("grand", "1", localProfileBody("grand")+leaf("grand")),
			}
			models := map[string]string{}
			for _, level := range []string{"child", "parent", "grand"} {
				models[level+"-leaf:1"], models[level+"-leaf:2"] = "", ""
			}
			options := workspaceOptions()
			options.Environment.Properties = map[string]string{"stage": stage}
			result := resolveComplexOptions(t, files, remoteModels(models), options)
			if result.Status != inventory.StatusComplete || !reflect.DeepEqual(result.Document.Analysis.Projects[0].Modules, []string{"app/pom.xml"}) {
				t.Fatalf("parent profile modules leaked: status=%s analysis=%+v issues=%+v", result.Status, result.Document.Analysis, result.AllDiagnostics())
			}
			for _, level := range []string{"child", "parent", "grand"} {
				want := "1"
				if stage == level {
					want = "2"
				}
				if got := resolvedVersions(result.Document, level+"-leaf"); !reflect.DeepEqual(got, []string{want}) {
					t.Fatalf("profile selection crossed POM boundary: stage=%s level=%s got=%v want=%s", stage, level, got, want)
				}
			}
		})
	}
}

func TestAggregatorActivationDoesNotActivateSameIDInChild(t *testing.T) {
	// Based on both engines' reactor-profile regressions: the root's matching
	// profile selects the child, but the child's same ID has no activation.
	files := map[string]string{
		"pom.xml":       fixtureProject("root", "1", `<profiles><profile><id>same</id><activation><property><name>feature</name></property></activation><modules><module>child</module></modules></profile></profiles>`),
		"child/pom.xml": `<project>` + parentDeclaration("root", "../pom.xml") + `<artifactId>child</artifactId><profiles><profile><id>same</id><modules><module>missing</module></modules><dependencies><dependency><groupId>fixture</groupId><artifactId>must-not-fetch</artifactId><version>1</version></dependency></dependencies></profile></profiles></project>`,
	}
	options := workspaceOptions()
	options.Environment.Properties = map[string]string{"feature": "true"}
	result := resolveComplexOptions(t, files, nil, options)
	if result.Status != inventory.StatusComplete || len(result.Document.Nodes) != 2 || inputSelection(t, result, "child/missing/pom.xml", "pom.xml").State != inventory.SelectionInactive {
		t.Fatalf("root selection activated the child's profile: %+v", result)
	}
}

func TestChildProfilePropertySelectsParentThenEachAncestorOwnProfile(t *testing.T) {
	child := `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>${parent.version.selected}</version><relativePath/></parent><artifactId>child</artifactId><profiles><profile><id>choose-parent</id><activation><property><name>feature</name></property></activation><properties><parent.version.selected>2</parent.version.selected></properties></profile></profiles></project>`
	parent := parentDeclaration("grand", "") + `<profiles><profile><id>local</id><activation><property><name>parent-only</name></property></activation><dependencies><dependency><groupId>fixture</groupId><artifactId>must-not-fetch</artifactId><version>1</version></dependency></dependencies></profile></profiles>`
	grand := `<profiles><profile><id>local</id><activation><property><name>feature</name></property></activation><dependencies><dependency><groupId>fixture</groupId><artifactId>leaf</artifactId><version>1</version></dependency></dependencies></profile></profiles>`
	result := resolveComplex(t, map[string]string{"pom.xml": child}, remoteModels(map[string]string{"parent:2": parent, "grand:1": grand, "leaf:1": ""}), inventory.MavenEnvironment{JDK: "17", Properties: map[string]string{"feature": "true"}})
	if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1"}) || len(result.Document.Components) != 1 {
		t.Fatalf("current/parent/ancestor activation order failed: %+v", result)
	}
}

func TestParentAndChildShareOneUnboundedJDKTarget(t *testing.T) {
	profile := func(key string) string {
		return `<properties><` + key + `>1</` + key + `></properties><profiles><profile><id>future</id><activation><jdk>99</jdk></activation><properties><` + key + `>2</` + key + `></properties></profile></profiles>`
	}
	child := `<project>` + parentDeclaration("parent", "") + `<artifactId>child</artifactId>` + profile("child.leaf.version") + fixtureDependencies(fixtureDependency("child-leaf", "${child.leaf.version}", "")) + `</project>`
	parent := profile("parent.leaf.version") + fixtureDependencies(fixtureDependency("parent-leaf", "${parent.leaf.version}", ""))
	result := resolveComplex(t, map[string]string{"pom.xml": child}, remoteModels(map[string]string{"parent:1": parent, "parent-leaf:1": "", "parent-leaf:2": "", "child-leaf:1": "", "child-leaf:2": ""}), inventory.MavenEnvironment{})
	if result.Status != inventory.StatusComplete {
		t.Fatalf("future target lost: %+v", result.AllDiagnostics())
	}
	components := map[string]inventory.Component{}
	for _, component := range result.Document.Components {
		components[component.ID] = component
	}
	pairs := map[string]map[string]string{}
	for _, node := range result.Document.Nodes {
		component := components[node.ComponentID]
		if component.Name != "child-leaf" && component.Name != "parent-leaf" {
			continue
		}
		condition := node.Context[contextScenario]
		if pairs[condition] == nil {
			pairs[condition] = map[string]string{}
		}
		pairs[condition][component.Name] = component.Version
	}
	if len(pairs) != 2 {
		t.Fatalf("future target was capped or mixed: %v", pairs)
	}
	seen := map[string]bool{}
	for _, pair := range pairs {
		if pair["child-leaf"] != pair["parent-leaf"] {
			t.Fatalf("parent and child used incompatible target facts: %v", pairs)
		}
		seen[pair["child-leaf"]] = true
	}
	if !seen["1"] || !seen["2"] {
		t.Fatalf("missing baseline/future branch: %v", pairs)
	}
}
