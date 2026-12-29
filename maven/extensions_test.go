package maven

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func extensionBuild(plugin bool, enabled string) string {
	coordinate := `<groupId>fixture</groupId><artifactId>extension</artifactId><version>${ext.version}</version>`
	if plugin {
		return `<build><plugins><plugin>` + coordinate + `<extensions>` + enabled + `</extensions></plugin></plugins></build>`
	}
	return `<build><extensions><extension>` + coordinate + `</extension></extensions></build>`
}

func extensionIssues(result inventory.Result) []inventory.Diagnostic {
	var issues []inventory.Diagnostic
	for _, issue := range result.AllDiagnostics() {
		if issue.Code == diagnosticUnsupportedExtension {
			issues = append(issues, issue)
		}
	}
	return issues
}

func TestExtensionImpactDependsOnModelRole(t *testing.T) {
	for _, plugin := range []bool{false, true} {
		body := `<properties><ext.version>2</ext.version></properties>` + extensionBuild(plugin, "true")
		for _, role := range []string{"project", "parent", "dependency", "bom"} {
			t.Run(strings.Join([]string{role, map[bool]string{true: "plugin", false: "build"}[plugin]}, "/"), func(t *testing.T) {
				root := fixtureDependencies(fixtureDependency("target", "1", ""))
				models := map[string]string{"target:1": ""}
				switch role {
				case "project":
					root += body
				case "parent":
					root += `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>`
					models["parent:1"] = body
				case "dependency":
					models["target:1"] = `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>`
					models["parent:1"] = body
				case "bom":
					root += fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))
					models["bom:1"] = body
				}
				result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", root)}, remoteModels(models), inventory.MavenEnvironment{JDK: "17"})
				issues := extensionIssues(result)
				if role == "bom" {
					if result.Status != inventory.StatusComplete || len(issues) != 0 {
						t.Fatalf("BOM build configuration leaked into importer: %+v", issues)
					}
					return
				}
				if len(issues) != 1 || len(issues[0].Evidence) != 1 || !strings.Contains(issues[0].Message, "fixture:extension:2") || issues[0].Evidence[0].NodeID == "" || issues[0].Evidence[0].InputSnapshot == "" {
					t.Fatalf("extension identity/source lost: %+v", issues)
				}
				want := inventory.StatusPartial
				if role == "dependency" {
					want = inventory.StatusComplete
					if issues[0].CoverageImpact != inventory.CoverageNone {
						t.Fatalf("dependency build extension affected consumer graph: %+v", issues)
					}
				}
				if result.Status != want || len(result.Document.Components) != 1 {
					t.Fatalf("status=%s want=%s components=%d", result.Status, want, len(result.Document.Components))
				}
			})
		}
	}
}

func TestCoreExtensionSnapshotAndInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name, xml, status string
		count             int
	}{
		{"active", `<extensions xmlns="http://maven.apache.org/EXTENSIONS/1.0.0"><extension><groupId>g</groupId><artifactId>core</artifactId><version>1</version></extension></extensions>`, inventory.StatusPartial, 1},
		{"namespace11", `<extensions xmlns="http://maven.apache.org/EXTENSIONS/1.1.0"><extension><groupId>g</groupId><artifactId>core</artifactId><version>1</version></extension></extensions>`, inventory.StatusPartial, 1},
		{"utf8BOM", "\ufeff" + `<extensions><extension><groupId>g</groupId><artifactId>core</artifactId><version>1</version></extension></extensions>`, inventory.StatusPartial, 1},
		{"empty", `<extensions><!-- <extension/> --></extensions>`, inventory.StatusComplete, 0},
		{"invalid", `<extensions><extension>`, inventory.StatusPartial, 0},
		{"doctype", `<!DOCTYPE extensions><extensions/>`, inventory.StatusPartial, 0},
		{"foreign", `<extensions xmlns="urn:foreign"><extension/></extensions>`, inventory.StatusPartial, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", fixtureDependencies(fixtureDependency("target", "1", ""))), ".mvn/extensions.xml": tc.xml}, remoteModels(map[string]string{"target:1": ""}), inventory.MavenEnvironment{JDK: "17"})
			issues := extensionIssues(result)
			if result.Status != tc.status || len(issues) != tc.count || len(result.Document.Components) != 1 {
				t.Fatalf("core extension handling: status=%s issues=%+v", result.Status, result.AllDiagnostics())
			}
			if tc.count > 0 && (issues[0].Evidence[0].Location.Path != ".mvn/extensions.xml" || issues[0].Evidence[0].InputSnapshot == "" || !strings.Contains(issues[0].Message, "g:core:1")) {
				t.Fatalf("core source evidence missing: %+v", issues)
			}
		})
	}
}

type extensionSourceFS struct {
	fs.FS
	reads   map[string]int
	blocked string
}

func (files extensionSourceFS) Open(name string) (fs.File, error) {
	files.reads[name]++
	if name == files.blocked {
		return nil, fs.ErrPermission
	}
	return files.FS.Open(name)
}

func TestCoreExtensionReadOnceAcrossModulesAndConditions(t *testing.T) {
	files := extensionSourceFS{FS: fstest.MapFS{
		"pom.xml":             {Data: []byte(fixtureProject("app", "1", `<profiles><profile><id>linux</id><activation><os><name>Linux</name></os></activation><modules><module>child</module></modules></profile></profiles>`))},
		"child/pom.xml":       {Data: []byte(fixtureProject("child", "1", ""))},
		".mvn/extensions.xml": {Data: []byte(`<extensions><extension><groupId>g</groupId><artifactId>core</artifactId><version>1</version></extension></extensions>`)},
	}, reads: map[string]int{}}
	result, err := Resolve(context.Background(), files, ResolveOptions{Environment: inventory.MavenEnvironment{JDK: "17"}})
	if err != nil || files.reads[".mvn/extensions.xml"] != 1 || len(result.Document.ProjectComponents) != 2 || len(result.Document.Nodes) != 3 || len(extensionIssues(result)) != 2 {
		t.Fatalf("core snapshot reread/lost across graphs: reads=%v error=%v result=%+v", files.reads, err, result)
	}
	for _, issue := range extensionIssues(result) {
		if issue.AttributionComplete || len(issue.Occurrences) != 0 || issue.Context[contextScenario] == "" {
			t.Fatal("session extension issue was attributed to a single project node")
		}
	}
}

func TestCoreExtensionInvocationBoundaryAndReadFailure(t *testing.T) {
	for _, tc := range []struct {
		name, blocked, status string
		nearest               bool
		limit                 int
	}{
		{"ancestor", "", inventory.StatusPartial, false, 0},
		{"nearestDirectory", "", inventory.StatusComplete, true, 0},
		{"unreadable", ".mvn/extensions.xml", inventory.StatusPartial, false, 0},
		{"bounded", "", inventory.StatusPartial, false, 256},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := `<extensions><extension><groupId>g</groupId><artifactId>core</artifactId><version>1</version></extension></extensions>`
			if tc.limit > 0 {
				data += strings.Repeat(" ", tc.limit)
			}
			models := fstest.MapFS{"nested/pom.xml": {Data: []byte(fixtureProject("app", "1", ""))}, ".mvn/extensions.xml": {Data: []byte(data)}}
			if tc.nearest {
				models["nested/.mvn/maven.config"] = &fstest.MapFile{Data: []byte("")}
			}
			files := extensionSourceFS{FS: models, reads: map[string]int{}, blocked: tc.blocked}
			result, err := Resolve(context.Background(), files, ResolveOptions{Options: Options{Path: "nested/pom.xml", MaxBytes: tc.limit}, Environment: inventory.MavenEnvironment{JDK: "17"}})
			if err != nil || result.Status != tc.status || len(result.Document.ProjectComponents) != 1 {
				t.Fatalf("boundary/error discarded project: error=%v result=%+v", err, result)
			}
			if tc.nearest && files.reads[".mvn/extensions.xml"] != 0 {
				t.Fatal("nearest .mvn directory failed to stop ancestor search")
			}
		})
	}
}

func TestExtensionPluginBoundaries(t *testing.T) {
	for _, build := range []string{
		extensionBuild(true, "false"),
		`<build><pluginManagement><plugins><plugin><artifactId>managed</artifactId><extensions>true</extensions></plugin></plugins></pluginManagement></build>`,
		`<profiles><profile><id>inactive</id>` + extensionBuild(true, "true") + `</profile></profiles>`,
	} {
		result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", build)}, nil, inventory.MavenEnvironment{JDK: "17"})
		if result.Status != inventory.StatusComplete || len(extensionIssues(result)) != 0 {
			t.Fatalf("inactive plugin treated as active extension: %+v", result.AllDiagnostics())
		}
	}
}

func TestInheritedPluginExtensionOverrides(t *testing.T) {
	parent := `<properties><ext.version>2</ext.version></properties>` + extensionBuild(true, "true")
	for _, tc := range []struct{ name, parent, child, status string }{
		{"disabled", parent, extensionBuild(true, "false"), inventory.StatusComplete},
		{"nonInherited", strings.Replace(parent, "<extensions>true</extensions>", "<extensions>true</extensions><inherited>false</inherited>", 1), "", inventory.StatusComplete},
		{"interpolatedFalse", parent, `<properties><enable>false</enable></properties>` + extensionBuild(true, "${enable}"), inventory.StatusComplete},
		{"managedActivated", `<build><pluginManagement><plugins><plugin><artifactId>extension</artifactId><version>2</version><extensions>true</extensions></plugin></plugins></pluginManagement></build>`, `<build><plugins><plugin><artifactId>extension</artifactId></plugin></plugins></build>`, inventory.StatusPartial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>` + tc.child
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", root)}, remoteModels(map[string]string{"parent:1": tc.parent}), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != tc.status {
				t.Fatalf("status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
			}
		})
	}
}
