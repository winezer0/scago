package maven

import (
	"context"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func workspaceOptions() ResolveOptions {
	return ResolveOptions{Workspace: true, Environment: inventory.MavenEnvironment{JDK: "17"}}
}

func workspaceInput(t *testing.T, result inventory.Result, name string) inventory.AnalysisInput {
	t.Helper()
	for _, input := range result.Document.Analysis.Inputs {
		if input.Path == name {
			return input
		}
	}
	t.Fatalf("missing input %s: %+v", name, result.Document.Analysis)
	return inventory.AnalysisInput{}
}

func TestWorkspaceInactiveProfileOwnershipAndIndependentNestedEntry(t *testing.T) {
	root := fixtureProject("root", "1", `<packaging>pom</packaging><modules><module>shared</module></modules><properties><folder>inactive</folder></properties><profiles><profile><id>off</id><properties><folder>inactive-child</folder></properties><modules><module>${folder}</module></modules></profile></profiles>`)
	result := resolveComplexOptions(t, map[string]string{
		"pom.xml": root, "shared/pom.xml": fixtureProject("shared", "1", ""),
		"inactive-child/pom.xml": fixtureProject("inactive", "1", fixtureDependencies(fixtureDependency("never-fetch", "1", ""))),
		"shared/tools/pom.xml":   fixtureProject("tools", "1", ""),
	}, nil, workspaceOptions())
	if result.Status != inventory.StatusComplete || !result.Document.Analysis.DiscoveryComplete || len(result.Document.Analysis.Projects) != 2 {
		t.Fatalf("status=%s analysis=%+v diagnostics=%+v", result.Status, result.Document.Analysis, result.AllDiagnostics())
	}
	for name, role := range map[string]string{"pom.xml": inventory.InputEntry, "shared/pom.xml": inventory.InputModule, "inactive-child/pom.xml": inventory.InputUnselected, "shared/tools/pom.xml": inventory.InputEntry} {
		input := workspaceInput(t, result, name)
		if input.Role != role || input.Snapshot == "" {
			t.Fatalf("%s: %+v", name, input)
		}
	}
	if got := workspaceInput(t, result, "inactive-child/pom.xml").Owners; !reflect.DeepEqual(got, []string{"pom.xml"}) {
		t.Fatalf("inactive module owners=%v", got)
	}
	if len(result.Document.Components) != 0 || len(result.Document.Nodes) != 3 {
		t.Fatalf("inactive dependencies were parsed: %+v", result.Document)
	}
}

func TestWorkspaceIndependentGAVDoesNotAuthorizeSourceSubstitution(t *testing.T) {
	result := resolveComplexOptions(t, map[string]string{
		"app/pom.xml":     fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", ""))),
		"library/pom.xml": fixtureProject("library", "1", fixtureDependencies(fixtureDependency("source-only", "1", ""))),
	}, remoteModels(map[string]string{
		"library:1": fixtureDependencies(fixtureDependency("published-only", "1", "")), "source-only:1": "", "published-only:1": "",
	}), workspaceOptions())
	if result.Status != inventory.StatusComplete || len(result.Document.Analysis.Projects) != 2 {
		t.Fatalf("status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
	}
	names := map[string]string{}
	for _, group := range [][]inventory.Component{result.Document.Components, result.Document.ProjectComponents} {
		for _, component := range group {
			names[component.ID] = component.Name
		}
	}
	appDependencies := map[string]bool{}
	consumedLibrary, projectLibrary := false, false
	for _, node := range result.Document.Nodes {
		if node.Context[contextEntry] == "app/pom.xml" && !node.Project {
			appDependencies[names[node.ComponentID]] = true
		}
		if names[node.ComponentID] == "library" {
			consumedLibrary = consumedLibrary || !node.Project
			projectLibrary = projectLibrary || node.Project
		}
	}
	if !reflect.DeepEqual(appDependencies, map[string]bool{"library": true, "published-only": true}) || !consumedLibrary || !projectLibrary {
		t.Fatalf("cross-entry source leak or role loss: app=%v consumed=%v project=%v", appDependencies, consumedLibrary, projectLibrary)
	}
}

func TestWorkspaceSharedModuleKeepsSeparateReactorOccurrences(t *testing.T) {
	files := map[string]string{
		"a/pom.xml":      fixtureProject("a", "1", `<modules><module>../shared</module></modules>`),
		"b/pom.xml":      fixtureProject("b", "1", `<modules><module>../shared</module></modules>`),
		"shared/pom.xml": fixtureProject("shared", "1", fixtureDependencies(fixtureDependency("leaf", "1", ""))),
	}
	result := resolveComplexOptions(t, files, remoteModels(map[string]string{"leaf:1": ""}), workspaceOptions())
	if result.Status != inventory.StatusComplete || len(result.Document.Analysis.Projects) != 2 || len(result.Document.Nodes) != 6 || len(result.Document.Relations) != 2 {
		t.Fatalf("merged independent occurrences: status=%s nodes=%d relations=%d analysis=%+v", result.Status, len(result.Document.Nodes), len(result.Document.Relations), result.Document.Analysis)
	}
	if got := workspaceInput(t, result, "shared/pom.xml").Owners; !reflect.DeepEqual(got, []string{"a/pom.xml", "b/pom.xml"}) {
		t.Fatalf("owners=%v", got)
	}
}

func TestWorkspaceSameGAVBOMsAndSharedConsumerRemainEntryLocal(t *testing.T) {
	root := fixtureProject("root", "1", `<modules><module>bom</module><module>../shared</module></modules>`)
	consumer := fixtureProject("consumer", "1", fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))+fixtureDependencies(fixtureDependency("leaf", "", "")))
	result := resolveComplexOptions(t, map[string]string{
		"a/pom.xml": root, "b/pom.xml": root,
		"a/bom/pom.xml":  fixtureProject("bom", "1", fixtureManagement(fixtureDependency("leaf", "1", ""))),
		"b/bom/pom.xml":  fixtureProject("bom", "1", fixtureManagement(fixtureDependency("leaf", "2", ""))),
		"shared/pom.xml": consumer,
	}, remoteModels(map[string]string{"leaf:1": "", "leaf:2": ""}), workspaceOptions())
	if result.Status != inventory.StatusComplete || len(result.Document.Analysis.Projects) != 2 {
		t.Fatalf("status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
	}
	versions := map[string]string{}
	components := map[string]inventory.Component{}
	for _, c := range result.Document.Components {
		components[c.ID] = c
	}
	for _, node := range result.Document.Nodes {
		if node.Context[contextModule] == "shared/pom.xml" && components[node.ComponentID].Name == "leaf" {
			versions[node.Context[contextEntry]] = components[node.ComponentID].Version
		}
	}
	if !reflect.DeepEqual(versions, map[string]string{"a/pom.xml": "1", "b/pom.xml": "2"}) {
		t.Fatalf("cross-entry BOM winner leak: %v", versions)
	}
}

func TestWorkspaceModulePathRulesAreSharedWithActiveTraversal(t *testing.T) {
	for _, prefix := range []string{"${basedir}", "${project.basedir}", "${pom.basedir}", "."} {
		t.Run(prefix, func(t *testing.T) {
			result := resolveComplexOptions(t, map[string]string{
				"nested/pom.xml":       fixtureProject("root", "1", `<properties><folder>`+prefix+`/child</folder></properties><modules><module>${folder}</module></modules>`),
				"nested/child/pom.xml": fixtureProject("child", "1", ""),
			}, nil, workspaceOptions())
			if result.Status != inventory.StatusComplete || len(result.Document.Analysis.Projects) != 1 || workspaceInput(t, result, "nested/child/pom.xml").Role != inventory.InputModule {
				t.Fatalf("module path resolution diverged: %+v %+v", result.Document.Analysis, result.AllDiagnostics())
			}
		})
	}
	options := workspaceOptions()
	options.Environment.Properties = map[string]string{"folder": "selected"}
	result := resolveComplexOptions(t, map[string]string{
		"pom.xml":          fixtureProject("root", "1", `<properties><folder>other</folder></properties><modules><module>${folder}</module></modules>`),
		"selected/pom.xml": fixtureProject("child", "1", ""),
	}, nil, options)
	if result.Status != inventory.StatusComplete || len(result.Document.Analysis.Projects) != 1 {
		t.Fatalf("user-property precedence lost: %+v", result)
	}
}

func TestWorkspaceSelectedModulesSurviveGraphRetentionLimit(t *testing.T) {
	options := workspaceOptions()
	options.Limits.Nodes = 1
	result := resolveComplexOptions(t, map[string]string{
		"pom.xml":       fixtureProject("root", "1", `<modules><module>child</module></modules>`),
		"child/pom.xml": fixtureProject("child", "1", ""),
	}, nil, options)
	if result.Status != inventory.StatusPartial || len(result.Document.Nodes) != 1 || !reflect.DeepEqual(result.Document.Analysis.Projects[0].Modules, []string{"child/pom.xml", "pom.xml"}) || workspaceInput(t, result, "child/pom.xml").Role != inventory.InputModule {
		t.Fatalf("selected model lost when graph was not retained: %+v", result)
	}
}

func TestWorkspaceFailureBoundaries(t *testing.T) {
	for _, test := range []struct {
		name            string
		files           map[string]string
		status          string
		projects, nodes int
	}{
		{"no POM", map[string]string{}, inventory.StatusComplete, 0, 0},
		{"no root POM", map[string]string{"nested/pom.xml": fixtureProject("nested", "1", "")}, inventory.StatusComplete, 1, 1},
		{"one invalid entry", map[string]string{"bad/pom.xml": "<project>", "good/pom.xml": fixtureProject("good", "1", "")}, inventory.StatusPartial, 2, 1},
		{"all invalid", map[string]string{"bad/pom.xml": "<project>"}, inventory.StatusFailed, 1, 0},
		{"missing artifact", map[string]string{"pom.xml": "<project><version>1</version></project>"}, inventory.StatusFailed, 1, 0},
		{"missing selected module", map[string]string{"pom.xml": fixtureProject("root", "1", `<modules><module>missing</module></modules>`)}, inventory.StatusPartial, 1, 1},
		{"unknown module property", map[string]string{"pom.xml": fixtureProject("root", "1", `<modules><module>${unknown}</module></modules>`), "other/pom.xml": fixtureProject("other", "1", "")}, inventory.StatusPartial, 2, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := resolveComplexOptions(t, test.files, nil, workspaceOptions())
			if result.Status != test.status || len(result.Document.Analysis.Projects) != test.projects || len(result.Document.Nodes) != test.nodes {
				t.Fatalf("status=%s nodes=%d analysis=%+v diagnostics=%+v", result.Status, len(result.Document.Nodes), result.Document.Analysis, result.AllDiagnostics())
			}
		})
	}
}

func TestWorkspaceCycleSelectionIncludesDescendantsAndIndependentControl(t *testing.T) {
	result := resolveComplexOptions(t, map[string]string{
		"z-a/pom.xml":         fixtureProject("a", "1", `<modules><module>../z-b</module><module>../a-child</module></modules>`),
		"z-b/pom.xml":         fixtureProject("b", "1", `<modules><module>../z-a</module></modules>`),
		"a-child/pom.xml":     fixtureProject("child", "1", ""),
		"independent/pom.xml": fixtureProject("independent", "1", ""),
	}, nil, workspaceOptions())
	if result.Status != inventory.StatusPartial || len(result.Document.Analysis.Projects) != 2 || len(result.Document.Nodes) != 4 || workspaceInput(t, result, "a-child/pom.xml").Role != inventory.InputModule {
		t.Fatalf("cycle omitted projects: status=%s analysis=%+v nodes=%d", result.Status, result.Document.Analysis, len(result.Document.Nodes))
	}
}

func TestWorkspaceConditionalModulesAndCustomPOMPaths(t *testing.T) {
	options := workspaceOptions()
	options.Environment.OS = inventory.MavenOS{} // OS remains an explicit condition.
	result := resolveComplexOptions(t, map[string]string{
		"pom.xml":   fixtureProject("root", "1", `<profiles><profile><id>linux</id><activation><os><name>Linux</name></os></activation><modules><module>child.xml</module></modules></profile></profiles>`),
		"child.xml": fixtureProject("child", "1", ""),
	}, nil, options)
	if result.Status != inventory.StatusComplete || len(result.Document.Analysis.Projects) != 1 || workspaceInput(t, result, "child.xml").Role != inventory.InputModule {
		t.Fatalf("status=%s analysis=%+v diagnostics=%+v", result.Status, result.Document.Analysis, result.AllDiagnostics())
	}
	conditions := map[string]bool{}
	for _, node := range result.Document.Nodes {
		conditions[node.Context[contextScenario]] = true
	}
	if len(conditions) != 2 {
		t.Fatalf("conditions collapsed: %v", conditions)
	}
}

func TestWorkspaceValidationExclusionsCancellationAndLimits(t *testing.T) {
	files := fstest.MapFS{"pom.xml": {Data: []byte(fixtureProject("root", "1", ""))}, ".git/pom.xml": {Data: []byte("broken")}, "link": {Mode: fs.ModeSymlink, Data: []byte("outside")}}
	result, err := Resolve(context.Background(), files, workspaceOptions())
	if err != nil || result.Status != inventory.StatusPartial || workspaceInput(t, result, ".git").Reason != reasonWorkspaceExcluded || workspaceInput(t, result, "link").Reason != reasonSymlink {
		t.Fatalf("exclusions result=%+v err=%v", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Resolve(ctx, files, workspaceOptions()); err != context.Canceled {
		t.Fatalf("cancel=%v", err)
	}
	for _, test := range []struct {
		name   string
		change func(*ResolveOptions)
	}{
		{"path", func(o *ResolveOptions) { o.Path = "nested/pom.xml" }},
		{"negative limit", func(o *ResolveOptions) { o.MaxModels = -1 }},
		{"JDK", func(o *ResolveOptions) { o.Environment.JDK = "invalid" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			o := workspaceOptions()
			test.change(&o)
			if _, err := Resolve(context.Background(), files, o); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
	o := workspaceOptions()
	o.MaxModels = 1
	limited := resolveComplexOptions(t, map[string]string{"a/pom.xml": fixtureProject("a", "1", ""), "b/pom.xml": fixtureProject("b", "1", "")}, nil, o)
	if limited.Status != inventory.StatusPartial || limited.Document.Analysis.DiscoveryComplete {
		t.Fatalf("limit=%+v", limited)
	}
	// Stable source identity must include the independent entry that changed.
	a := resolveComplexOptions(t, map[string]string{"a/pom.xml": fixtureProject("a", "1", "")}, nil, workspaceOptions())
	b := resolveComplexOptions(t, map[string]string{"a/pom.xml": strings.Replace(fixtureProject("a", "1", ""), "<version>1</version>", "<version>2</version>", 1)}, nil, workspaceOptions())
	if a.Origin.InputSnapshot == b.Origin.InputSnapshot {
		t.Fatal("workspace snapshot ignored source bytes")
	}
}

type deniedWorkspaceFS struct {
	fs.FS
	denied string
}

func (files deniedWorkspaceFS) Open(name string) (fs.File, error) {
	if name == files.denied {
		return nil, fs.ErrPermission
	}
	return files.FS.Open(name)
}

func TestWorkspaceUnreadableDirectoriesAndPOMsKeepIndependentSuccess(t *testing.T) {
	files := fstest.MapFS{"blocked/pom.xml": {Data: []byte(fixtureProject("blocked", "1", ""))}, "good/pom.xml": {Data: []byte(fixtureProject("good", "1", ""))}}
	for _, denied := range []string{"blocked", "blocked/pom.xml"} {
		t.Run(denied, func(t *testing.T) {
			result, err := Resolve(context.Background(), deniedWorkspaceFS{FS: files, denied: denied}, workspaceOptions())
			if err != nil || result.Status != inventory.StatusPartial || result.Document.Analysis.DiscoveryComplete || len(result.Document.Nodes) != 1 {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			input := workspaceInput(t, result, denied)
			if denied == "blocked/pom.xml" && (input.Role != inventory.InputEntry || input.Reason != reasonSourceDenied || result.Document.Analysis.Projects[0].Status != inventory.StatusFailed) {
				t.Fatalf("source cause lost: %+v", input)
			}
		})
	}
}

func TestWorkspaceCoreExtensionsBelongToInvocationEntry(t *testing.T) {
	result := resolveComplexOptions(t, map[string]string{
		"a/pom.xml": fixtureProject("a", "1", ""), "b/pom.xml": fixtureProject("b", "1", ""),
		"a/.mvn/extensions.xml": `<extensions><extension><groupId>fixture</groupId><artifactId>custom</artifactId><version>1</version></extension></extensions>`,
	}, nil, workspaceOptions())
	projects := result.Document.Analysis.Projects
	if result.Status != inventory.StatusPartial || len(projects) != 2 || projects[0].Status != inventory.StatusPartial || projects[1].Status != inventory.StatusComplete {
		t.Fatalf("core extension leaked across entries: %+v", projects)
	}
}

func TestWorkspaceInheritedModulePropertyAndInvalidSourceEvidence(t *testing.T) {
	result := resolveComplexOptions(t, map[string]string{
		"root/pom.xml":       `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath>../parent.xml</relativePath></parent><artifactId>root</artifactId><modules><module>${child.path}</module></modules></project>`,
		"parent.xml":         fixtureProject("parent", "1", `<properties><child.path>child</child.path></properties>`),
		"root/child/pom.xml": fixtureProject("child", "1", ""),
	}, nil, workspaceOptions())
	if result.Status != inventory.StatusComplete || len(result.Document.Analysis.Projects) != 1 || workspaceInput(t, result, "root/child/pom.xml").Role != inventory.InputModule {
		t.Fatalf("inherited ownership failed: %+v", result)
	}
	for _, test := range []struct {
		name, body, reason string
		limit              int
	}{
		{"invalid XML", "<project>", reasonXMLInvalid, 0},
		{"missing artifact", "<project/>", reasonArtifactMissing, 0},
		{"size bound", fixtureProject("root", "1", ""), reasonSourceLimit, 8},
	} {
		t.Run(test.name, func(t *testing.T) {
			o := workspaceOptions()
			o.MaxBytes = test.limit
			result := resolveComplexOptions(t, map[string]string{"pom.xml": test.body}, nil, o)
			input := workspaceInput(t, result, "pom.xml")
			if result.Status != inventory.StatusFailed || input.Reason != test.reason {
				t.Fatalf("source reason=%+v status=%s", input, result.Status)
			}
			if test.limit == 0 && input.Snapshot == "" {
				t.Fatal("accepted invalid source bytes lost their digest")
			}
		})
	}
}
