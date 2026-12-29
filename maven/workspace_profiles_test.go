package maven

import (
	"reflect"
	"slices"
	"testing"

	"github.com/winezer0/scago/inventory"
)

// Preserve MurphySec's module_profiles_test.go contract: inactive missing/broken
// modules cannot become coverage failures or standalone roots during discovery.
func TestWorkspaceRetainsExistingProfileSelectionRules(t *testing.T) {
	const profiles = `<modules><module>regular</module><module>shared</module></modules><profiles><profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><modules><module>default</module><module>shared</module></modules></profile><profile><id>selected</id><modules><module>selected</module><module>shared</module></modules></profile><profile><id>property</id><activation><property><name>feature</name><value>enabled</value></property></activation><modules><module>property</module></modules></profile><profile><id>inactive</id><modules><module>missing</module><module>broken</module></modules><dependencies><dependency><groupId>fixture</groupId><artifactId>must-not-fetch</artifactId><version>1</version></dependency></dependencies></profile></profiles>`
	for _, test := range []struct {
		name       string
		profiles   []string
		properties map[string]string
		module     string
	}{
		{"default", nil, nil, "default"},
		{"explicit", []string{"selected"}, nil, "selected"},
		{"disable after enable", []string{"selected", "!selected"}, nil, "default"},
		{"disable before enable", []string{"!selected", "selected"}, nil, "default"},
		{"property", nil, map[string]string{"feature": "enabled"}, "property"},
		{"disabled default", []string{"!default"}, nil, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := workspaceOptions()
			options.Environment.Profiles = test.profiles
			options.Environment.Properties = test.properties
			files := map[string]string{"pom.xml": fixtureProject("root", "1", profiles), "broken/pom.xml": "<project><broken>"}
			for _, name := range []string{"regular", "shared", "default", "selected", "property"} {
				files[name+"/pom.xml"] = fixtureProject(name, "1", "")
			}
			result := resolveComplexOptions(t, files, nil, options)
			if result.Status != inventory.StatusComplete || !result.Document.Analysis.DiscoveryComplete || hasIncompleteDiagnostic(result.AllDiagnostics()) || len(result.Document.Analysis.Projects) != 1 {
				t.Fatalf("inactive configuration affected selected graph: status=%s analysis=%+v diagnostics=%+v", result.Status, result.Document.Analysis, result.AllDiagnostics())
			}
			want := []string{"pom.xml", "regular/pom.xml", "shared/pom.xml"}
			if test.module != "" {
				want = append(want, test.module+"/pom.xml")
			}
			got := result.Document.Analysis.Projects[0].Modules
			for _, issue := range result.AllDiagnostics() {
				if issue.Code != diagnosticModuleSelection || issue.Severity != inventory.DiagnosticSeverityInfo || issue.Incomplete() {
					t.Fatalf("inactive source produced a warning: %+v", issue)
				}
			}
			for _, name := range want {
				if !slices.Contains(got, name) {
					t.Fatalf("modules=%v want=%v", got, want)
				}
			}
			if len(got) != len(want) {
				t.Fatalf("modules=%v want=%v", got, want)
			}
			for _, name := range []string{"missing/pom.xml", "broken/pom.xml"} {
				input := workspaceInput(t, result, name)
				if input.Role != inventory.InputUnselected || input.Reason != reasonNotSelected || !reflect.DeepEqual(input.Owners, []string{"pom.xml"}) {
					t.Fatalf("inactive module resurrected: %+v", input)
				}
				if inputSelection(t, result, name, "pom.xml").State != inventory.SelectionInactive {
					t.Fatalf("confirmed inactive input lost its selection proof: %+v", input)
				}
			}
		})
	}
}

func TestWorkspaceSelectedBrokenModuleStillReportsPartial(t *testing.T) {
	options := workspaceOptions()
	options.Environment.Profiles = []string{"selected"}
	result := resolveComplexOptions(t, map[string]string{
		"pom.xml":        fixtureProject("root", "1", `<profiles><profile><id>selected</id><modules><module>broken</module><module>missing</module></modules></profile></profiles>`),
		"broken/pom.xml": "<project>",
	}, nil, options)
	if result.Status != inventory.StatusPartial || result.Document.Analysis.DiscoveryComplete || len(result.Document.Nodes) != 1 {
		t.Fatalf("selected source failure was hidden: %+v", result)
	}
	for _, name := range []string{"broken/pom.xml", "missing/pom.xml"} {
		input := workspaceInput(t, result, name)
		if input.Role != inventory.InputInvalid {
			t.Fatalf("selected invalid source was marked inactive: %+v", input)
		}
	}
}

func TestWorkspaceUnknownIsNotInactiveAndKnownFalseVetoesUnknown(t *testing.T) {
	for _, test := range []struct {
		name, activation string
		profiles         []string
		selected         bool
	}{
		{"unknown OS", `<os><version>unknown</version></os>`, nil, true},
		{"unknown target environment", `<property><name>env.SCAGO_PROFILE_HOST_MARKER</name><value>yes</value></property>`, nil, true},
		{"unknown target file", `<file><exists>marker</exists></file>`, nil, true},
		{"known false AND unknown", `<os><version>unknown</version></os><property><name>absent</name></property>`, nil, false},
		{"disabled unknown", `<os><version>unknown</version></os>`, []string{"!conditional"}, false},
		{"production JDK domain", `<jdk>[7,)</jdk>`, nil, true},
		{"outside production JDK domain", `<jdk>[1.5,1.7)</jdk>`, nil, false},
		{"legacy Java 8 remains possible", `<jdk>1.8</jdk>`, nil, true},
		{"future Java remains possible", `<jdk>99</jdk>`, nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("JAVA_VERSION", "1.5")
			t.Setenv("SCAGO_PROFILE_HOST_MARKER", "yes")
			options := workspaceOptions()
			options.Environment.JDK = ""
			options.Environment.Profiles = test.profiles
			result := resolveComplexOptions(t, map[string]string{
				"pom.xml":       fixtureProject("root", "1", `<profiles><profile><id>conditional</id><activation>`+test.activation+`</activation><modules><module>child</module></modules></profile></profiles>`),
				"child/pom.xml": fixtureProject("child", "1", ""),
			}, nil, options)
			if result.Status != inventory.StatusComplete || len(result.Document.Analysis.Projects) != 1 || (workspaceInput(t, result, "child/pom.xml").Role == inventory.InputModule) != test.selected {
				t.Fatalf("profile rule changed: status=%s analysis=%+v diagnostics=%+v", result.Status, result.Document.Analysis, result.AllDiagnostics())
			}
		})
	}
}

func TestWorkspaceInactiveOwnershipFailureDoesNotAffectIndependentProject(t *testing.T) {
	result := resolveComplexOptions(t, map[string]string{
		"pom.xml":                      fixtureProject("root", "1", `<profiles><profile><id>off</id><modules><module>inactive</module></modules></profile></profiles>`),
		"inactive/pom.xml":             fixtureProject("inactive", "1", `<modules><module>${unresolved}</module></modules>`),
		"inactive/independent/pom.xml": fixtureProject("independent", "1", ""),
	}, nil, workspaceOptions())
	if result.Status != inventory.StatusComplete || !result.Document.Analysis.DiscoveryComplete || len(result.Document.Analysis.Projects) != 2 || hasIncompleteDiagnostic(result.AllDiagnostics()) {
		t.Fatalf("inactive ownership failure became selected coverage: %+v", result)
	}
	if input := workspaceInput(t, result, "inactive/independent/pom.xml"); input.Role != inventory.InputEntry {
		t.Fatalf("directory pruning omitted an independent project: %+v", input)
	}
}
