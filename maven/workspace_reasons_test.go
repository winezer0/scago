package maven

import (
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestWorkspaceExplainsNativeProfileExclusion(t *testing.T) {
	for _, test := range []struct {
		name, activation, extra, reason string
		profiles                        []string
	}{
		{"disabled", `<jdk>[17,)</jdk>`, "", "profile_explicitly_disabled", []string{"!off"}},
		{"not requested", "", "", "profile_not_activated", nil},
		{"condition false", `<jdk>[99,)</jdk>`, "", "profile_condition_not_matched", nil},
		{"default suppressed", `<activeByDefault>true</activeByDefault>`, `<profile><id>other</id><activation><jdk>[17,)</jdk></activation></profile>`, "default_profile_suppressed", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := workspaceOptions()
			options.Environment.Profiles = test.profiles
			root := fixtureProject("root", "1", `<profiles><profile><id>off</id><activation>`+test.activation+`</activation><modules><module>child</module></modules></profile>`+test.extra+`</profiles>`)
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root, "child/pom.xml": fixtureProject("child", "1", "")}, nil, options)
			selection := inputSelection(t, result, "child/pom.xml", "pom.xml")
			if result.Status != inventory.StatusComplete || selection.State != inventory.SelectionInactive || selection.Reason != test.reason {
				t.Fatalf("status=%s selection=%+v", result.Status, selection)
			}
			found := false
			for _, issue := range result.AllDiagnostics() {
				if issue.Code == diagnosticModuleSelection && issue.POM == "child/pom.xml" {
					found = strings.Contains(issue.Message, "pom.xml") && strings.Contains(issue.Message, "profile=off") && strings.Contains(issue.Message, test.reason)
					if test.name == "default suppressed" && !strings.Contains(issue.Message, "suppressed_by=other") {
						t.Fatalf("suppressing profile missing: %s", issue.Message)
					}
				}
			}
			if !found {
				t.Fatalf("native cause missing: %+v", result.AllDiagnostics())
			}
		})
	}
}

func TestWorkspaceAncestorCauseChain(t *testing.T) {
	result := resolveComplexOptions(t, map[string]string{
		"pom.xml":             fixtureProject("root", "1", `<profiles><profile><id>off</id><modules><module>child</module></modules></profile></profiles>`),
		"child/pom.xml":       fixtureProject("child", "1", `<modules><module>grand</module></modules>`),
		"child/grand/pom.xml": fixtureProject("grand", "1", ""),
	}, nil, workspaceOptions())
	selection := inputSelection(t, result, "child/grand/pom.xml", "pom.xml")
	if selection.State != inventory.SelectionInactive || selection.Reason != "owner_module_not_selected" {
		t.Fatalf("selection=%+v", selection)
	}
	for _, issue := range result.AllDiagnostics() {
		if issue.POM == "child/grand/pom.xml" && issue.Code == diagnosticModuleSelection && strings.Contains(issue.Message, "child/pom.xml") && strings.Contains(issue.Message, "profile=off") && strings.Contains(issue.Message, "profile_not_activated") && len(issue.Evidence) == 2 {
			return
		}
	}
	t.Fatalf("ancestor cause/evidence missing: %+v", result.AllDiagnostics())
}

func TestWorkspaceDependencyGapsDoNotInvalidateModuleSelection(t *testing.T) {
	for _, body := range []string{
		fixtureManagement(fixtureDependency("missing-bom", "1", `<type>pom</type><scope>import</scope>`)),
		fixtureDependencies(fixtureDependency("missing-dependency", "1", "")),
	} {
		t.Run(body, func(t *testing.T) {
			root := fixtureProject("root", "1", body+`<profiles><profile><id>off</id><modules><module>child</module></modules></profile></profiles>`)
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root, "child/pom.xml": fixtureProject("child", "1", "")}, nil, workspaceOptions())
			if result.Status != inventory.StatusPartial || !result.Document.Analysis.Projects[0].SelectionComplete || inputSelection(t, result, "child/pom.xml", "pom.xml").State != inventory.SelectionInactive {
				t.Fatalf("dependency gap changed module proof: %+v", result)
			}
		})
	}
}

func TestDefaultProfileFallsBackWhenItsConditionIsFalse(t *testing.T) {
	for _, activation := range []string{`<jdk>[99,)</jdk>`, `<os><name>Windows</name></os>`} {
		t.Run(activation, func(t *testing.T) {
			options := workspaceOptions()
			options.Environment.OS.Name = "Linux"
			root := fixtureProject("root", "1", `<profiles><profile><id>default</id><activation><activeByDefault>true</activeByDefault>`+activation+`</activation><modules><module>child</module></modules></profile></profiles>`)
			result := resolveComplexOptions(t, map[string]string{"pom.xml": root, "child/pom.xml": fixtureProject("child", "1", "")}, nil, options)
			if result.Status != inventory.StatusComplete || inputSelection(t, result, "child/pom.xml", "pom.xml").State != inventory.SelectionActive {
				t.Fatalf("default fallback lost: %+v", result.Document.Analysis)
			}
		})
	}
}
