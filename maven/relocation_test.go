package maven

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func relocationXML(fields string) string {
	return `<distributionManagement><relocation>` + fields + `</relocation></distributionManagement>`
}

func TestRelocationCanonicalGraphAndEvidence(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("old", "1", "")))
	models := remoteModels(map[string]string{
		"old:1":     relocationXML(`<artifactId>middle</artifactId>`) + fixtureDependencies(fixtureDependency("stale", "1", "")),
		"middle:1":  relocationXML(`<artifactId>current</artifactId><version>2</version>`),
		"current:2": fixtureDependencies(fixtureDependency("leaf", "1", "")), "leaf:1": "",
	})
	result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{})
	want := []string{"pkg:maven/fixture/app@1 -> pkg:maven/fixture/current@2", "pkg:maven/fixture/current@2 -> pkg:maven/fixture/leaf@1"}
	if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedEdges(result.Document), want) {
		t.Fatalf("status=%s edges=%v diagnostics=%+v", result.Status, resolvedEdges(result.Document), result.AllDiagnostics())
	}
	var replacements []string
	for _, decision := range result.Document.Decisions {
		if decision.Kind != inventory.DecisionReplacement {
			continue
		}
		if len(decision.DeclarationIDs) != 1 || decision.NodeID == "" || len(decision.Evidence) < 2 {
			t.Fatalf("unlinked relocation evidence: %+v", decision)
		}
		replacements = append(replacements, decision.Original+" -> "+decision.Effective)
	}
	wantReplacements := []string{"pkg:maven/fixture/old@1 -> pkg:maven/fixture/middle@1", "pkg:maven/fixture/middle@1 -> pkg:maven/fixture/current@2"}
	slices.Sort(replacements)
	slices.Sort(wantReplacements)
	if !reflect.DeepEqual(replacements, wantReplacements) {
		t.Fatalf("replacement chain=%v", replacements)
	}
	if err := inventory.ValidateReferences(result.Document); err != nil {
		t.Fatal(err)
	}
	for _, component := range result.Document.Components {
		if component.Name != "current" {
			continue
		}
		resolved := inventory.DeclarationResolutions(result.Document)[component.Declarations[0].ID]
		if resolved.Conflict || resolved.Version != "2" || len(resolved.DecisionIDs) != 3 {
			t.Fatalf("relocation query disagrees with resolved graph: %+v", resolved)
		}
	}
}

func TestRelocationFailuresRetainFacts(t *testing.T) {
	for _, test := range []struct{ name, old, current, code string }{
		{"missing target", relocationXML(`<artifactId>current</artifactId>`), "", inventory.MetadataNotFound},
		{"cycle", relocationXML(`<artifactId>current</artifactId>`), relocationXML(`<artifactId>old</artifactId>`), "mvn_relocation_cycle"},
		{"empty self redirect", relocationXML(""), "", "mvn_relocation_cycle"},
		{"unresolved target", relocationXML(`<artifactId>${missing}</artifactId>`), "", "mvn_relocation_invalid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			models := remoteModels(map[string]string{"old:1": test.old, "known:1": ""})
			if test.current != "" {
				models["fixture/current/1/current-1.pom"] = fixtureProject("current", "1", test.current)
			}
			root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("old", "1", "")+fixtureDependency("known", "1", "")))
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{})
			if result.Status != inventory.StatusPartial || len(resolvedVersions(result.Document, "known")) != 1 || len(result.Document.Components) != 2 {
				t.Fatalf("status=%s components=%+v", result.Status, result.Document.Components)
			}
			found := false
			for _, issue := range result.AllDiagnostics() {
				found = found || issue.Code == test.code && issue.Incomplete()
			}
			if !found {
				t.Fatalf("missing reason %s: %+v", test.code, result.AllDiagnostics())
			}
		})
	}
}

func TestRelocationMediatesCanonicalIdentity(t *testing.T) {
	for _, test := range []struct{ name, roots, managed, want string }{
		{"old first", fixtureDependency("old", "1", "") + fixtureDependency("current", "2", ""), "", "2"},
		{"new first", fixtureDependency("current", "2", "") + fixtureDependency("old", "1", ""), "", "2"},
		{"different parents retain first at equal depth", fixtureDependency("left", "1", "") + fixtureDependency("right", "1", ""), "", "1"},
		{"different parents reversed", fixtureDependency("right", "1", "") + fixtureDependency("left", "1", ""), "", "2"},
		{"hard target range", fixtureDependency("old", "1", "") + fixtureDependency("current", "[2]", ""), "", "2"},
		{"range on old coordinate", fixtureDependency("old", "[1]", ""), "", "1"},
		{"transitive target management", fixtureDependency("bridge", "1", ""), fixtureManagement(fixtureDependency("current", "2", "")), "2"},
		{"target range constrains direct conflict", fixtureDependency("current", "3", "") + fixtureDependency("bridge", "1", ""), fixtureManagement(fixtureDependency("current", "[1,3)", "")), "2"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixtureProject("app", "1", test.managed+fixtureDependencies(test.roots))
			models := remoteModels(map[string]string{
				"left:1":     fixtureDependencies(fixtureDependency("old", "1", "")),
				"right:1":    fixtureDependencies(fixtureDependency("current", "2", "")),
				"old:1":      relocationXML(`<artifactId>current</artifactId>`),
				"bridge:1":   fixtureDependencies(fixtureDependency("old", "1", "")),
				"current:1":  fixtureDependencies(fixtureDependency("leaf-one", "1", "")),
				"current:2":  fixtureDependencies(fixtureDependency("leaf-two", "1", "")),
				"current:3":  "",
				"leaf-one:1": "", "leaf-two:1": "",
			})
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{})
			if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "current"), []string{test.want}) || len(resolvedVersions(result.Document, "old")) != 0 {
				t.Fatalf("status=%s versions=%v edges=%v diagnostics=%+v", result.Status, resolvedVersions(result.Document, "current"), resolvedEdges(result.Document), result.AllDiagnostics())
			}
			leaf := "leaf-one"
			if test.want == "2" {
				leaf = "leaf-two"
			}
			if len(resolvedVersions(result.Document, leaf)) != 1 {
				t.Fatalf("wrong selected closure: %v", resolvedEdges(result.Document))
			}
			requireRelocationResolutions(t, result.Document)
		})
	}
}

func TestRelocationDoesNotRewriteModelRoles(t *testing.T) {
	for _, role := range []string{"root", "parent", "BOM", "reactor"} {
		t.Run(role, func(t *testing.T) {
			redirect := relocationXML(`<artifactId>unavailable</artifactId>`)
			root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("known", "1", "")))
			files := map[string]string{}
			models := remoteModels(map[string]string{"known:1": "", "old:1": redirect + fixtureManagement(fixtureDependency("known", "1", ""))})
			switch role {
			case "root":
				root = fixtureProject("app", "1", redirect)
			case "parent":
				root = `<project><parent><groupId>fixture</groupId><artifactId>old</artifactId><version>1</version><relativePath/></parent><artifactId>app</artifactId>` + fixtureDependencies(fixtureDependency("known", "", "")) + `</project>`
			case "BOM":
				root = fixtureProject("app", "1", fixtureManagement(fixtureDependency("old", "1", `<type>pom</type><scope>import</scope>`))+fixtureDependencies(fixtureDependency("known", "", "")))
			case "reactor":
				root = fixtureProject("app", "1", `<modules><module>old</module></modules>`+fixtureDependencies(fixtureDependency("old", "1", "")))
				files["old/pom.xml"] = fixtureProject("old", "1", redirect+fixtureDependencies(fixtureDependency("known", "1", "")))
			}
			files["pom.xml"] = root
			result := resolveComplexOptions(t, files, models, ResolveOptions{})
			if result.Status != inventory.StatusComplete || len(resolvedVersions(result.Document, "unavailable")) != 0 {
				t.Fatalf("model role redirected: status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
			}
		})
	}
}

func TestRelocationPreservesVariantAndBounds(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("old", "1", `<type>test-jar</type>`)))
	models := remoteModels(map[string]string{"old:1": `<properties><target>current</target></properties>` + relocationXML(`<artifactId>${target}</artifactId>`), "current:1": relocationXML(`<artifactId>last</artifactId>`), "last:1": ""})
	for _, depth := range []int{0, 1} {
		t.Run(string(rune('0'+depth)), func(t *testing.T) {
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{MaxModelDepth: depth})
			if len(result.Document.Components) != 1 {
				t.Fatalf("lost fact: %+v", result.Document.Components)
			}
			if depth == 1 {
				requireBudgetGap(t, result)
				return
			}
			component := result.Document.Components[0]
			if result.Status != inventory.StatusComplete || component.PURL != "pkg:maven/fixture/last@1?classifier=tests" {
				t.Fatalf("variant lost: %+v", component)
			}
			requireRelocationResolutions(t, result.Document)
		})
	}
}

func TestLosingDescriptorDoesNotExploreItsProfiles(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("current", "1", "")+fixtureDependency("bridge", "1", "")))
	models := remoteModels(map[string]string{
		"current:1": "", "bridge:1": fixtureDependencies(fixtureDependency("current", "2", "")),
		"current:2": `<profiles><profile><id>irrelevant</id><activation><file><exists>${java.home}/src.zip</exists></file></activation><dependencies>` + fixtureDependency("missing", "1", "") + `</dependencies></profile></profiles>`,
	})
	result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{})
	if result.Status != inventory.StatusComplete || len(result.Document.Nodes) != 3 || len(result.Document.Relations) != 3 {
		t.Fatalf("losing descriptor introduced target branches: status=%s nodes=%d edges=%v", result.Status, len(result.Document.Nodes), resolvedEdges(result.Document))
	}
}

func TestUnreadLosingDescriptorCannotProveCanonicalIdentity(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("current", "1", "")+fixtureDependency("bridge", "1", "")))
	models := remoteModels(map[string]string{"current:1": "", "bridge:1": fixtureDependencies(fixtureDependency("current", "2", ""))})
	result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{})
	if result.Status != inventory.StatusPartial || !reflect.DeepEqual(resolvedVersions(result.Document, "current"), []string{"1"}) {
		t.Fatalf("unknown redirect treated as a known alias: %+v", result)
	}
	for _, issue := range result.AllDiagnostics() {
		if issue.Code == inventory.MetadataNotFound && issue.POM == "fixture:current:2" && len(issue.Evidence) == 1 {
			return
		}
	}
	t.Fatal("unread declaration evidence lost")
}

func TestRelocationXMLDoesNotRejectShadeConfiguration(t *testing.T) {
	const shade = `<build><plugins><plugin><artifactId>maven-shade-plugin</artifactId><configuration><relocations><relocation><pattern>one</pattern></relocation><relocation><pattern>two</pattern></relocation></relocations></configuration></plugin></plugins></build>`
	for _, test := range []struct {
		name, body string
		invalid    bool
	}{
		{"shade multiple relocations", shade, false},
		{"duplicate coordinate relocation", `<distributionManagement><relocation/><relocation/></distributionManagement>`, true},
		{"duplicate distribution management", `<distributionManagement/><distributionManagement/>`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Parse(context.Background(), []byte(fixtureProject("app", "1", test.body)), Options{})
			if (err != nil) != test.invalid {
				t.Fatalf("error=%v invalid=%v", err, test.invalid)
			}
		})
	}
}

func TestRelocationGroupAndProfilePropertyEvidence(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("old", "1", "")))
	models := remoteModels(map[string]string{"old:1": relocationXML(`<groupId>${target.group}</groupId><artifactId>current</artifactId>`) + `<profiles><profile><id>move</id><activation><jdk>[17,)</jdk></activation><properties><target.group>other.group</target.group></properties></profile></profiles>`})
	models["other/group/current/1/current-1.pom"] = `<project><groupId>other.group</groupId><artifactId>current</artifactId><version>1</version></project>`
	result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{Environment: inventory.MavenEnvironment{JDK: "17"}})
	if result.Status != inventory.StatusComplete || len(result.Document.Components) != 1 || result.Document.Components[0].PURL != "pkg:maven/other.group/current@1" {
		t.Fatalf("group redirect lost: %+v", result)
	}
	requireRelocationResolutions(t, result.Document)
	for _, decision := range result.Document.Decisions {
		if decision.Kind != inventory.DecisionReplacement {
			continue
		}
		for _, ref := range decision.Evidence {
			if ref.NodeID == relocationSection && ref.InputSnapshot != "" {
				return
			}
		}
	}
	t.Fatal("descriptor relocation evidence missing")
}

func TestRelocationIsNeitherInheritedNorProfileInjected(t *testing.T) {
	for _, role := range []string{"parent", "profile"} {
		t.Run(role, func(t *testing.T) {
			redirect := relocationXML(`<artifactId>unavailable</artifactId>`)
			body := `<profiles><profile><id>move</id><activation><jdk>[17,)</jdk></activation>` + redirect + `</profile></profiles>`
			models := remoteModels(map[string]string{"old:1": body})
			if role == "parent" {
				models = remoteModels(map[string]string{"old:1": `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>`, "parent:1": redirect})
			}
			root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("old", "1", "")))
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{Environment: inventory.MavenEnvironment{JDK: "17"}})
			if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "old"), []string{"1"}) {
				t.Fatalf("model merge injected relocation: %+v", result)
			}
			for _, decision := range result.Document.Decisions {
				if decision.Kind == inventory.DecisionReplacement {
					t.Fatalf("unexpected replacement: %+v", decision)
				}
			}
		})
	}
}

func TestRelocationTargetScopeAndExclusions(t *testing.T) {
	const exclusion = `<exclusions><exclusion><groupId>fixture</groupId><artifactId>leaf</artifactId></exclusion></exclusions>`
	for _, excludeTarget := range []bool{false, true} {
		t.Run(fmt.Sprint(excludeTarget), func(t *testing.T) {
			extra := ""
			if excludeTarget {
				extra = `<exclusions><exclusion><groupId>fixture</groupId><artifactId>current</artifactId></exclusion></exclusions>`
			}
			root := fixtureProject("app", "1", fixtureManagement(fixtureDependency("current", "2", `<scope>runtime</scope>`+exclusion))+fixtureDependencies(fixtureDependency("bridge", "1", extra)))
			models := remoteModels(map[string]string{"bridge:1": fixtureDependencies(fixtureDependency("old", "1", "")), "old:1": relocationXML(`<artifactId>current</artifactId>`), "current:1": "", "current:2": fixtureDependencies(fixtureDependency("leaf", "1", ""))})
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{})
			if result.Status != inventory.StatusComplete || len(resolvedVersions(result.Document, "old")) != 0 || len(resolvedVersions(result.Document, "leaf")) != 0 || (len(resolvedVersions(result.Document, "current")) == 0) != excludeTarget {
				t.Fatalf("canonical exclusion failed: status=%s edges=%v", result.Status, resolvedEdges(result.Document))
			}
			if excludeTarget {
				return
			}
			for _, component := range result.Document.Components {
				if component.Name == "current" && (component.Version != "2" || component.Declarations[0].EffectiveScope != scopeRuntime) {
					t.Fatalf("target management lost: %+v", component)
				}
			}
			requireRelocationResolutions(t, result.Document)
		})
	}
}

func requireRelocationResolutions(t *testing.T, document inventory.Document) {
	t.Helper()
	resolutions := inventory.DeclarationResolutions(document)
	for _, component := range document.Components {
		for _, declaration := range component.Declarations {
			if declaration.SubjectPURL == "" {
				continue
			}
			value, exists := resolutions[declaration.ID]
			if !exists || value.Conflict || value.Excluded || value.Version != component.Version || value.PURL != component.PURL || value.ComponentID != component.ID || value.NodeID != declaration.NodeID {
				t.Fatalf("shared query disagrees with resolved graph: declaration=%+v result=%+v component=%+v", declaration, value, component)
			}
		}
	}
}
