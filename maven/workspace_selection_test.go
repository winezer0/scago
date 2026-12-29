package maven

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func inputSelection(t *testing.T, result inventory.Result, name, entry string) inventory.InputSelection {
	t.Helper()
	for _, selection := range workspaceInput(t, result, name).Selections {
		if selection.Entry == entry {
			return selection
		}
	}
	t.Fatalf("missing selection for %s under %s", name, entry)
	return inventory.InputSelection{}
}

func TestWorkspaceSelectionEvidenceAndTargetDomain(t *testing.T) {
	for _, test := range []struct {
		name, activation, jdk, state string
		profiles                     []string
	}{
		{"no implicit activation", "", "17", inventory.SelectionInactive, nil},
		{"explicit activation", "", "17", inventory.SelectionActive, []string{"selected"}},
		{"disable wins", `<jdk>[17,)</jdk>`, "17", inventory.SelectionInactive, []string{"!selected", "selected"}},
		{"known matching target", `<jdk>[17,)</jdk>`, "17", inventory.SelectionActive, nil},
		{"known false veto", `<os><version>unknown</version></os><property><name>absent</name></property>`, "17", inventory.SelectionInactive, nil},
		{"unknown OS", `<os><version>unknown</version></os>`, "17", inventory.SelectionConditional, nil},
		{"unknown target file", `<file><exists>marker</exists></file>`, "17", inventory.SelectionConditional, nil},
		{"future JDK has no ceiling", `<jdk>99</jdk>`, "", inventory.SelectionConditional, nil},
		{"outside production domain", `<jdk>[1.5,1.7)</jdk>`, "", inventory.SelectionInactive, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := workspaceOptions()
			options.Environment.JDK, options.Environment.Profiles = test.jdk, test.profiles
			result := resolveComplexOptions(t, map[string]string{
				"pom.xml":       fixtureProject("root", "1", `<profiles><profile><id>selected</id><activation>`+test.activation+`</activation><modules><module>child</module></modules></profile></profiles>`),
				"child/pom.xml": fixtureProject("child", "1", ""),
			}, nil, options)
			selection := inputSelection(t, result, "child/pom.xml", "pom.xml")
			if result.Status != inventory.StatusComplete || selection.State != test.state || len(selection.Conditions) == 0 {
				t.Fatalf("status=%s selection=%+v", result.Status, selection)
			}
			if test.state == inventory.SelectionActive {
				return
			}
			found := false
			for _, issue := range result.AllDiagnostics() {
				if issue.Code != diagnosticModuleSelection || issue.POM != "child/pom.xml" {
					continue
				}
				found = true
				if issue.Severity != inventory.DiagnosticSeverityInfo || issue.Incomplete() || len(issue.Evidence) != 1 {
					t.Fatalf("invalid selection diagnostic: %+v", issue)
				}
				ref := issue.Evidence[0]
				if ref.NodeID != "profiles/selected/modules/0" || ref.OriginalName != "child" || ref.Location.Path != "pom.xml" || ref.InputSnapshot != workspaceInput(t, result, "pom.xml").Snapshot {
					t.Fatalf("declaration witness lost: %+v", ref)
				}
			}
			if !found {
				t.Fatal("selection diagnostic missing after JSON readback")
			}
		})
	}
}

func TestWorkspaceSharedSelectionAndInactiveDescendants(t *testing.T) {
	result := resolveComplexOptions(t, map[string]string{
		"a/pom.xml":              fixtureProject("a", "1", `<profiles><profile><id>off</id><modules><module>../shared</module><module>../inactive</module></modules></profile></profiles>`),
		"b/pom.xml":              fixtureProject("b", "1", `<modules><module>../shared</module></modules>`),
		"shared/pom.xml":         fixtureProject("shared", "1", ""),
		"inactive/pom.xml":       fixtureProject("inactive", "1", `<profiles><profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><modules><module>child</module></modules></profile></profiles>`),
		"inactive/child/pom.xml": fixtureProject("child", "1", fixtureDependencies(fixtureDependency("must-not-fetch", "1", ""))),
	}, nil, workspaceOptions())
	if result.Status != inventory.StatusComplete || len(result.Document.Analysis.Projects) != 2 || len(result.Document.Nodes) != 3 {
		t.Fatalf("inactive descendants became entries: %+v", result)
	}
	for name, state := range map[string]string{"a/pom.xml": inventory.SelectionInactive, "b/pom.xml": inventory.SelectionActive} {
		if got := inputSelection(t, result, "shared/pom.xml", name).State; got != state {
			t.Fatalf("shared under %s: %s", name, got)
		}
	}
	if inputSelection(t, result, "inactive/child/pom.xml", "a/pom.xml").State != inventory.SelectionInactive {
		t.Fatal("inactive owner was bypassed by active child profile")
	}
	for _, issue := range result.AllDiagnostics() {
		if issue.Code == diagnosticModuleSelection && issue.POM == "shared/pom.xml" {
			t.Fatalf("shared module advertised globally as inactive: %+v", issue)
		}
	}
}

func TestWorkspaceSelectionSurvivesSourceAndGraphFailures(t *testing.T) {
	for _, test := range []struct {
		name, body, role string
		nodes            int
	}{
		{"missing", "", inventory.InputInvalid, 0},
		{"broken", "<project>", inventory.InputInvalid, 0},
		{"retention bound", fixtureProject("child", "1", ""), inventory.InputModule, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := workspaceOptions()
			if test.nodes > 0 {
				options.Limits.Nodes = test.nodes
			}
			files := map[string]string{"pom.xml": fixtureProject("root", "1", `<modules><module>child</module></modules>`)}
			if test.body != "" {
				files["child/pom.xml"] = test.body
			}
			result := resolveComplexOptions(t, files, nil, options)
			input := workspaceInput(t, result, "child/pom.xml")
			if result.Status != inventory.StatusPartial || input.Role != test.role || inputSelection(t, result, input.Path, "pom.xml").State != inventory.SelectionActive {
				t.Fatalf("selected input mislabeled: status=%s input=%+v", result.Status, input)
			}
		})
	}
}

func TestWorkspaceExplorationLimitCannotProveInactivity(t *testing.T) {
	files := map[string]string{}
	var profiles strings.Builder
	profiles.WriteString("<profiles>")
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&profiles, `<profile><id>bit%d</id><activation><file><exists>marker%d</exists></file></activation><modules><module>child%d</module></modules></profile>`, i, i, i)
		files[fmt.Sprintf("child%d/pom.xml", i)] = fixtureProject(fmt.Sprintf("child%d", i), "1", "")
	}
	profiles.WriteString("</profiles>")
	files["pom.xml"] = fixtureProject("root", "1", profiles.String())
	result := resolveComplexOptions(t, files, nil, workspaceOptions())
	if result.Status != inventory.StatusPartial || !slices.Contains(result.Document.Analysis.Projects[0].DiagnosticCodes, inventory.DiagnosticProfileExplorationLimited) {
		t.Fatalf("exploration limit hidden: %+v", result)
	}
	unexplored := 0
	for _, input := range result.Document.Analysis.Inputs {
		selection := inputSelection(t, result, input.Path, "pom.xml")
		if selection.State == inventory.SelectionInactive {
			t.Fatalf("unfinished frontier marked inactive: %+v", input)
		}
		if selection.State == inventory.SelectionUnexplored {
			unexplored++
			if len(selection.Conditions) != 0 {
				t.Fatal("unexplored input has a completed witness")
			}
		}
	}
	if unexplored == 0 {
		t.Fatal("fixture did not exercise an unexplored module")
	}
}

func TestWorkspaceParentCycleDoesNotHideExplicitModuleSelection(t *testing.T) {
	// Parent failure does not prevent reaching an explicit child declaration.
	root := `<project><parent><groupId>fixture</groupId><artifactId>root</artifactId><version>1</version><relativePath>pom.xml</relativePath></parent><artifactId>root</artifactId><version>1</version><modules><module>child</module></modules></project>`
	result := resolveComplexOptions(t, map[string]string{"pom.xml": root, "child/pom.xml": fixtureProject("child", "1", "")}, nil, workspaceOptions())
	if result.Status != inventory.StatusPartial || !reflect.DeepEqual(result.Document.Analysis.Projects[0].Modules, []string{"child/pom.xml", "pom.xml"}) {
		t.Fatalf("cycle recovery lost selected modules: %+v", result)
	}
	if inputSelection(t, result, "child/pom.xml", "pom.xml").State != inventory.SelectionActive {
		t.Fatal("a recoverable parent issue changed an explicit module selection")
	}
}

func TestWorkspaceDepthLimitedChildIsSelectedButDescendantsUnexplored(t *testing.T) {
	options := workspaceOptions()
	options.MaxModelDepth = 1
	result := resolveComplexOptions(t, map[string]string{
		"pom.xml":             fixtureProject("root", "1", `<modules><module>child</module></modules>`),
		"child/pom.xml":       fixtureProject("child", "1", `<modules><module>grand</module></modules>`),
		"child/grand/pom.xml": fixtureProject("grand", "1", ""),
	}, nil, options)
	if result.Status != inventory.StatusPartial || result.Document.Analysis.Projects[0].SelectionComplete {
		t.Fatalf("model boundary implied complete selection: %+v", result)
	}
	if input := workspaceInput(t, result, "child/pom.xml"); input.Role != inventory.InputModule || inputSelection(t, result, input.Path, "pom.xml").State != inventory.SelectionActive {
		t.Fatalf("depth-limited selected child became inactive: %+v", input)
	}
	if inputSelection(t, result, "child/grand/pom.xml", "pom.xml").State != inventory.SelectionUnexplored {
		t.Fatal("unvisited descendant was claimed inactive")
	}
}

func TestWorkspaceInactiveOwnerWithoutArtifactStillOwnsDeclaredChildren(t *testing.T) {
	result := resolveComplexOptions(t, map[string]string{
		"pom.xml":                fixtureProject("root", "1", `<profiles><profile><id>off</id><modules><module>inactive</module></modules></profile></profiles>`),
		"inactive/pom.xml":       `<project><modules><module>child</module></modules></project>`,
		"inactive/child/pom.xml": fixtureProject("child", "1", fixtureDependencies(fixtureDependency("must-not-fetch", "1", ""))),
	}, nil, workspaceOptions())
	if result.Status != inventory.StatusComplete || len(result.Document.Analysis.Projects) != 1 || len(result.Document.Nodes) != 1 || len(result.Document.Components) != 0 {
		t.Fatalf("parseable inactive owner lost its structural boundary: status=%s analysis=%+v diagnostics=%+v", result.Status, result.Document.Analysis, result.AllDiagnostics())
	}
	if inputSelection(t, result, "inactive/child/pom.xml", "pom.xml").State != inventory.SelectionInactive {
		t.Fatal("grandchild bypassed its inactive owner")
	}
}

func TestWorkspaceSelectedInvalidOwnerDoesNotResurrectChildAsEntry(t *testing.T) {
	result := resolveComplexOptions(t, map[string]string{
		"pom.xml":       `<project><modules><module>child</module></modules></project>`,
		"child/pom.xml": fixtureProject("child", "1", fixtureDependencies(fixtureDependency("must-not-fetch", "1", ""))),
	}, nil, workspaceOptions())
	if result.Status != inventory.StatusFailed || len(result.Document.Analysis.Projects) != 1 || len(result.Document.Nodes) != 0 || inputSelection(t, result, "child/pom.xml", "pom.xml").State != inventory.SelectionUnexplored {
		t.Fatalf("failed entry promoted a declared child into independent success: %+v", result)
	}
}

func TestWorkspaceUnknownModelEffectCannotProveModuleExclusion(t *testing.T) {
	root := fixtureProject("root", "1", `<build><extensions><extension><groupId>fixture</groupId><artifactId>unknown</artifactId><version>1</version></extension></extensions></build><profiles><profile><id>off</id><modules><module>child</module></modules></profile></profiles>`)
	result := resolveComplexOptions(t, map[string]string{"pom.xml": root, "child/pom.xml": fixtureProject("child", "1", "")}, nil, workspaceOptions())
	if result.Status != inventory.StatusPartial || result.Document.Analysis.Projects[0].SelectionComplete || inputSelection(t, result, "child/pom.xml", "pom.xml").State != inventory.SelectionUnexplored {
		t.Fatalf("unknown extension was treated as an exclusion proof: %+v", result)
	}
}
