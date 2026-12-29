package maven

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestUnusedProfileValuesDoNotExploreTargets(t *testing.T) {
	var profiles, managed strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&profiles, `<profile><id>flag-%d</id><activation><property><name>env.FLAG_%d</name></property></activation><properties><unused.%d>2</unused.%d></properties></profile>`, i, i, i, i)
		managed.WriteString(fixtureDependency(fmt.Sprintf("unused-%d", i), fmt.Sprintf("${unused.%d}", i), ""))
	}
	for _, test := range []struct{ name, extra string }{
		{"default build properties", `<profiles><profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><properties><compiler>17</compiler></properties></profile>` + profiles.String() + `</profiles>`},
		{"unused managed versions", `<profiles>` + profiles.String() + `</profiles>` + fixtureManagement(managed.String())},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixtureProject("app", "1", test.extra+fixtureDependencies(fixtureDependency("leaf", "1", "")))
			result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"leaf:1": ""}), inventory.MavenEnvironment{})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 1 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"1"}) {
				t.Fatalf("irrelevant values expanded: status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
			}
		})
	}
}

func TestManagedConditionalVersionIsReadOnlyWhenSelected(t *testing.T) {
	const values = `<properties><chosen>1</chosen></properties><profiles><profile><id>ci</id><activation><property><name>env.CI</name></property></activation><properties><chosen>2</chosen></properties></profile></profiles>`
	for _, test := range []struct {
		name, version, body string
		graphs              int
		versions            []string
	}{
		{"explicit version", "1", values, 1, []string{"1"}},
		{"selected management", "", values, 2, []string{"1", "2"}},
		{"default suppression", "", `<properties><chosen>1</chosen></properties><profiles><profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><properties><chosen>3</chosen></properties></profile><profile><id>ci</id><activation><property><name>env.CI</name></property></activation><build/></profile></profiles>`, 2, []string{"1", "3"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixtureProject("app", "1", test.body+fixtureManagement(fixtureDependency("leaf", "${chosen}", ""))+fixtureDependencies(fixtureDependency("leaf", test.version, "")))
			result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"leaf:1": "", "leaf:2": "", "leaf:3": ""}), inventory.MavenEnvironment{})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != test.graphs || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), test.versions) {
				t.Fatalf("managed outcomes: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "leaf"), result.AllDiagnostics())
			}
			if test.graphs > 1 {
				for _, c := range result.Document.Components {
					for _, d := range c.Declarations {
						if len(d.Conditions) != 1 || !strings.Contains(d.Conditions[0], "env.CI") {
							t.Fatalf("missing condition: %+v", d)
						}
					}
				}
			}
		})
	}
}

func TestBOMManagedVersionRetainsDefiningProperties(t *testing.T) {
	const bom = `<properties><chosen>1</chosen></properties><profiles><profile><id>ci</id><activation><property><name>env.CI</name></property></activation><properties><chosen>2</chosen></properties></profile></profiles>`
	for _, used := range []bool{false, true} {
		t.Run(fmt.Sprint(used), func(t *testing.T) {
			name, version := "leaf", ""
			wantGraphs, want := 2, []string{"1", "2"}
			if !used {
				name, version = "other", "3"
				wantGraphs, want = 1, []string{"3"}
			}
			// The importing project's property must not rewrite the BOM's lexical value.
			root := fixtureProject("app", "1", `<properties><chosen>3</chosen></properties>`+fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))+fixtureDependencies(fixtureDependency(name, version, "")))
			models := remoteModels(map[string]string{"bom:1": bom + fixtureManagement(fixtureDependency("leaf", "${chosen}", "")), "leaf:1": "", "leaf:2": "", "other:3": ""})
			result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != wantGraphs || !reflect.DeepEqual(resolvedVersions(result.Document, name), want) {
				t.Fatalf("BOM lexical context: status=%s graphs=%d versions=%v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, name))
			}
		})
	}
}

func TestDescriptorModulesDoNotBecomeSourceSelections(t *testing.T) {
	const profile = `<profiles><profile><id>extra</id><activation><property><name>env.CI</name></property></activation><modules><module>missing</module></modules></profile></profiles>`
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
	result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"library:1": profile}), inventory.MavenEnvironment{})
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 1 {
		t.Fatalf("remote module split: status=%s graphs=%d", result.Status, len(result.Document.Graphs))
	}
	// The same declaration in selected source does require both module outcomes.
	source := fixtureProject("app", "1", profile)
	selected := resolveComplex(t, map[string]string{"pom.xml": source, "missing/pom.xml": fixtureProject("child", "1", "")}, nil, inventory.MavenEnvironment{})
	if selected.Status != inventory.StatusComplete || len(selected.Document.Graphs) != 3 {
		t.Fatalf("source modules lost: status=%s graphs=%d", selected.Status, len(selected.Document.Graphs))
	}
}

func TestConfiguredExplorationRetainsNecessaryConditionalComponents(t *testing.T) {
	var profiles strings.Builder
	models := map[string]string{"base:1": ""}
	for i := range 5 {
		name := fmt.Sprintf("leaf-%d", i)
		models[name+":1"] = ""
		fmt.Fprintf(&profiles, `<profile><id>flag-%d</id><activation><property><name>env.FLAG_%d</name></property></activation><dependencies>%s</dependencies></profile>`, i, i, fixtureDependency(name, "1", ""))
	}
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("base", "1", ""))+`<profiles>`+profiles.String()+`</profiles>`)
	for _, test := range []struct {
		name   string
		limit  int
		status string
		graphs int
	}{
		{"restricted", 1, inventory.StatusPartial, 1},
		{"default", 0, inventory.StatusPartial, 16},
		{"exhaustive", 32, inventory.StatusComplete, 32},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := ResolveOptions{Exploration: inventory.MavenExplorationLimits{MaxCompleted: test.limit}}
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, remoteModels(models), options)
			if result.Status != test.status || len(result.Document.Graphs) != test.graphs || !reflect.DeepEqual(resolvedVersions(result.Document, "base"), []string{"1"}) {
				t.Fatalf("status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
			}
			if test.status == inventory.StatusComplete && len(result.Document.Components) != 6 {
				t.Fatal("completed exploration lost a conditional component")
			}
			for _, component := range result.Document.Components {
				for _, declaration := range component.Declarations {
					if len(declaration.Conditions) == 0 {
						t.Fatal("conditional path lost its hypothesis")
					}
				}
			}
		})
	}
}
