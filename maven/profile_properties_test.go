package maven

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func propertyProfile(name, value, body string) string {
	return `<profile><id>target</id><activation><property><name>` + name + `</name><value>` + value + `</value></property></activation>` + body + `</profile>`
}

func scenarioPackages(result inventory.Result) map[string][]string {
	identities := map[string]string{}
	for _, component := range result.Document.Components {
		identities[component.ID] = component.PURL
	}
	groups := map[string][]string{}
	for _, node := range result.Document.Nodes {
		condition := node.Context[contextScenario]
		if _, exists := groups[condition]; !exists {
			groups[condition] = nil
		}
		if identity := identities[node.ComponentID]; !node.Project && identity != "" {
			groups[condition] = append(groups[condition], identity)
		}
	}
	for _, packages := range groups {
		sort.Strings(packages)
	}
	return groups
}

func assertScenarioPackages(t *testing.T, result inventory.Result, want [][]string) {
	t.Helper()
	var actual, expected []string
	for _, packages := range scenarioPackages(result) {
		actual = append(actual, strings.Join(packages, "\n"))
	}
	for _, packages := range want {
		packages = append([]string(nil), packages...)
		sort.Strings(packages)
		expected = append(expected, strings.Join(packages, "\n"))
	}
	sort.Strings(actual)
	sort.Strings(expected)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("conditional graphs differ: actual=%q expected=%q", actual, expected)
	}
}

func TestUnknownOSProfileDependencyVersionAndNegation(t *testing.T) {
	for _, test := range []struct {
		name, body string
		want       [][]string
	}{
		{"dependency", `<profiles>` + propertyProfile(osDetectedBitness, "64", fixtureDependencies(fixtureDependency("leaf", "1", ""))) + `</profiles>`, [][]string{{"pkg:maven/fixture/library@1"}, {"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf@1"}}},
		{"version", `<properties><leaf.version>1</leaf.version></properties>` + fixtureDependencies(fixtureDependency("leaf", "${leaf.version}", "")) + `<profiles>` + propertyProfile(osDetectedBitness, "64", `<properties><leaf.version>2</leaf.version></properties>`) + `</profiles>`, [][]string{{"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf@1"}, {"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf@2"}}},
		{"negated presence", `<profiles>` + propertyProfile("!"+osDetectedBitness, "", fixtureDependencies(fixtureDependency("leaf", "1", ""))) + `</profiles>`, [][]string{{"pkg:maven/fixture/library@1"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
			result, trace := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": test.body, "leaf:1": "", "leaf:2": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Windows", Arch: "amd64"}})
			if result.Status != inventory.StatusComplete || !trace.exhaustive || !trace.boundariesComplete {
				t.Fatalf("conditional coverage lost: %+v %+v", trace, result.AllDiagnostics())
			}
			assertScenarioPackages(t, result, test.want)
			for condition := range scenarioPackages(result) {
				if len(test.want) > 1 && !strings.Contains(condition, `target=["property","","os.detected.bitness","64"]`) {
					t.Fatalf("missing target condition: %s", condition)
				}
			}
			for _, declaration := range result.Document.Declarations {
				if len(test.want) > 1 && (len(declaration.Conditions) != 1 || declaration.Conditions[0] != declaration.Context[contextScenario]) {
					t.Fatalf("declaration lost conditional ownership: %+v", declaration)
				}
			}
		})
	}
}

func TestOSProfileExplicitAndPhaseBoundaries(t *testing.T) {
	for _, test := range []struct {
		name        string
		environment inventory.MavenEnvironment
		source      bool
		selected    bool
	}{
		{"user 64", inventory.MavenEnvironment{Properties: map[string]string{osDetectedBitness: "64"}}, false, true},
		{"user 32", inventory.MavenEnvironment{Properties: map[string]string{osDetectedBitness: "32"}}, false, false},
		{"explicitly active", inventory.MavenEnvironment{Profiles: []string{"target"}}, false, true},
		{"explicitly disabled", inventory.MavenEnvironment{Profiles: []string{"!target"}}, false, false},
		{"source before injection", inventory.MavenEnvironment{}, true, false},
		{"source user override", inventory.MavenEnvironment{Properties: map[string]string{osDetectedBitness: "64"}}, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			profile := `<profiles>` + propertyProfile(osDetectedBitness, "64", fixtureDependencies(fixtureDependency("leaf", "1", ""))) + `</profiles>`
			body, library := osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")), profile
			if test.source {
				body += profile
				library = ""
			}
			result, _ := resolveOSFixture(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, map[string]string{"library:1": library, "leaf:1": ""}, test.environment)
			if result.Status != inventory.StatusComplete || len(scenarioPackages(result)) != 1 || (len(resolvedVersions(result.Document, "leaf")) > 0) != test.selected {
				t.Fatalf("explicit/phase decision incorrect: %+v %+v", scenarioPackages(result), result.AllDiagnostics())
			}
		})
	}
}

func TestOSReleasePresenceIsConditionalOnlyOnPossibleLinux(t *testing.T) {
	for _, test := range []struct {
		name, property, os string
		scenarios          int
		leaf               bool
	}{
		{"Linux release", osDetectedRelease, "Linux", 2, true},
		{"Linux release absence", "!" + osDetectedRelease, "Linux", 2, true},
		{"Linux like", osDetectedReleaseLikePrefix + "debian", "Linux", 2, true},
		{"unknown target release", osDetectedRelease, "", 2, true},
		{"Windows release absent", osDetectedRelease, "Windows", 1, false},
		{"Windows negated release", "!" + osDetectedRelease, "Windows", 1, true},
		{"version is not injected", osDetectedPrefix + "version", "Linux", 1, false},
		{"unknown property is absent", osDetectedPrefix + "invented", "Linux", 1, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
			library := `<profiles>` + propertyProfile(test.property, "", fixtureDependencies(fixtureDependency("leaf", "1", ""))) + `</profiles>`
			result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": library, "leaf:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: test.os, Arch: "amd64"}})
			if result.Status != inventory.StatusComplete || len(scenarioPackages(result)) != test.scenarios || (len(resolvedVersions(result.Document, "leaf")) > 0) != test.leaf {
				t.Fatalf("release uncertainty wrong: %+v %+v", scenarioPackages(result), result.AllDiagnostics())
			}
		})
	}
}

func TestOSProfileUnknownConditionSuppressesDefaultPerScenario(t *testing.T) {
	root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
	fallback := `<profile><id>fallback</id><activation><activeByDefault>true</activeByDefault></activation>` + fixtureDependencies(fixtureDependency("fallback", "1", "")) + `</profile>`
	tool := `<build><plugins><plugin><groupId>fixture</groupId><artifactId>tool</artifactId><version>1</version></plugin></plugins></build>`
	library := `<profiles>` + fallback + propertyProfile(osDetectedBitness, "64", tool) + `</profiles>`
	result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": library, "fallback:1": ""}, inventory.MavenEnvironment{})
	if result.Status != inventory.StatusComplete {
		t.Fatal(result.AllDiagnostics())
	}
	assertScenarioPackages(t, result, [][]string{{"pkg:maven/fixture/library@1"}, {"pkg:maven/fixture/library@1", "pkg:maven/fixture/fallback@1"}})
	for condition, packages := range scenarioPackages(result) {
		if len(packages) == 2 && !strings.Contains(condition, `!(target=["property","","os.detected.bitness","64"])`) {
			t.Fatalf("default leaked into active target: %s", condition)
		}
	}
}

func TestOSProfileUnknownFactsDoNotForkUnusedOrImpossibleModels(t *testing.T) {
	for _, test := range []struct{ name, body string }{
		{"unused property", `<profiles>` + propertyProfile(osDetectedBitness, "64", `<properties><unused>2</unused></properties>`) + `</profiles>`},
		{"build only", `<profiles>` + propertyProfile(osDetectedBitness, "64", `<build><finalName>unused</finalName></build>`) + `</profiles>`},
		{"known false conjunction", strings.Replace(propertyProfile(osDetectedBitness, "64", fixtureDependencies(fixtureDependency("leaf", "1", ""))), `<property>`, `<os><name>Linux</name></os><property>`, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := test.body
			if test.name == "known false conjunction" {
				body = `<profiles>` + body + `</profiles>`
			}
			root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
			result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": body}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Windows", Arch: "amd64"}})
			if result.Status != inventory.StatusComplete || len(scenarioPackages(result)) != 1 || len(result.Document.Components) != 1 {
				t.Fatalf("irrelevant/false condition created work: %+v %+v", scenarioPackages(result), result.AllDiagnostics())
			}
		})
	}
}

func TestOSProfileFactsAreSharedAcrossDescriptors(t *testing.T) {
	models := map[string]string{}
	var dependencies, active []string
	for i := 0; i < 8; i++ {
		library, leaf := fmt.Sprintf("library-%d", i), fmt.Sprintf("leaf-%d", i)
		dependencies = append(dependencies, fixtureDependency(library, "1", ""))
		models[library+":1"] = `<profiles>` + propertyProfile(osDetectedBitness, "64", fixtureDependencies(fixtureDependency(leaf, "1", ""))) + `</profiles>`
		models[leaf+":1"] = ""
		active = append(active, "pkg:maven/fixture/"+library+"@1", "pkg:maven/fixture/"+leaf+"@1")
	}
	root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(strings.Join(dependencies, "")))
	result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{})
	if result.Status != inventory.StatusComplete || len(scenarioPackages(result)) != 2 {
		t.Fatalf("one fact became independent profile choices: %+v", result.AllDiagnostics())
	}
	for _, packages := range scenarioPackages(result) {
		if len(packages) != 8 && len(packages) != len(active) {
			t.Fatalf("mixed mutually incompatible branches: %+v", packages)
		}
	}
}

func TestOSProfileValueConditionsRemainMutuallyExclusive(t *testing.T) {
	profiles := ""
	for _, value := range []string{"32", "64"} {
		profile := propertyProfile(osDetectedBitness, value, fixtureDependencies(fixtureDependency("leaf-"+value, "1", "")))
		profiles += strings.Replace(profile, `<id>target</id>`, `<id>bits-`+value+`</id>`, 1)
	}
	root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
	result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": `<profiles>` + profiles + `</profiles>`, "leaf-32:1": "", "leaf-64:1": ""}, inventory.MavenEnvironment{})
	if result.Status != inventory.StatusComplete {
		t.Fatal(result.AllDiagnostics())
	}
	assertScenarioPackages(t, result, [][]string{{"pkg:maven/fixture/library@1"}, {"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf-32@1"}, {"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf-64@1"}})
}

func TestOSProfileRemoteChoicesDoNotReactivateSourceModules(t *testing.T) {
	profile := propertyProfile(osDetectedBitness, "64", `<modules><module>forbidden</module></modules>`)
	root := fixtureProject("app", "1", osExtensionFixture+`<packaging>pom</packaging><profiles>`+profile+`</profiles>`+fixtureDependencies(fixtureDependency("library", "1", "")))
	library := `<profiles>` + propertyProfile(osDetectedBitness, "64", fixtureDependencies(fixtureDependency("leaf", "1", ""))) + `</profiles>`
	result, trace := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": library, "leaf:1": ""}, inventory.MavenEnvironment{})
	if result.Status != inventory.StatusComplete || len(scenarioPackages(result)) != 2 || !reflect.DeepEqual(trace.modules, []string{"pom.xml"}) || !trace.boundariesComplete {
		t.Fatalf("remote choice leaked into source selection: %+v %+v", trace, result.AllDiagnostics())
	}
}

func TestOSProfileInheritedConditionalVersion(t *testing.T) {
	parent := `<properties><leaf.version>1</leaf.version></properties><profiles>` + propertyProfile(osDetectedBitness, "64", `<properties><leaf.version>2</leaf.version></properties>`) + `</profiles>`
	library := parentDeclaration("parent", "") + fixtureDependencies(fixtureDependency("leaf", "${leaf.version}", ""))
	root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
	result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": library, "parent:1": parent, "leaf:1": "", "leaf:2": ""}, inventory.MavenEnvironment{})
	if result.Status != inventory.StatusComplete {
		t.Fatal(result.AllDiagnostics())
	}
	assertScenarioPackages(t, result, [][]string{{"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf@1"}, {"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf@2"}})
}

func TestOSProfileExhaustionKeepsExistingExplorationBoundary(t *testing.T) {
	models := map[string]string{}
	profiles := ""
	for i := 0; i < 5; i++ {
		leaf := fmt.Sprintf("leaf-%d", i)
		profile := propertyProfile(osDetectedReleaseLikePrefix+leaf, "", fixtureDependencies(fixtureDependency(leaf, "1", "")))
		profiles += strings.Replace(profile, `<id>target</id>`, `<id>`+leaf+`</id>`, 1)
		models[leaf+":1"] = ""
	}
	models["library:1"] = `<profiles>` + profiles + `</profiles>`
	root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
	result, trace := resolveOSFixture(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}})
	found := false
	for _, issue := range result.AllDiagnostics() {
		found = found || issue.Code == inventory.DiagnosticProfileExplorationLimited && len(issue.UnknownConditions) > 0
	}
	if result.Status != inventory.StatusPartial || trace.exhaustive || !found || len(result.Document.Components) == 0 {
		t.Fatalf("incomplete frontier was published as complete: %+v %+v", trace, result.AllDiagnostics())
	}
	view, err := result.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil || view.Status != inventory.StatusPartial {
		t.Fatalf("scope hid unfinished target conditions: %v %+v", err, view)
	}
}
