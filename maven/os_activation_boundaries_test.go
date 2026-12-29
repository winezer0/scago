package maven

import (
	"context"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func TestOSActivationDetectionFailureRetainsBothPresenceBranches(t *testing.T) {
	for _, target := range []inventory.MavenOS{
		{Name: "Darwin", Arch: "amd64"},
		{Name: "Linux", Arch: "arm64"},
	} {
		t.Run(target.Name+"/"+target.Arch, func(t *testing.T) {
			positive := propertyProfile(osDetectedBitness, "", fixtureDependencies(fixtureDependency("present", "1", "")))
			negative := strings.Replace(propertyProfile("!"+osDetectedBitness, "", fixtureDependencies(fixtureDependency("absent", "1", ""))), "<id>target</id>", "<id>absent</id>", 1)
			source := `<profiles>` + propertyProfile("!"+osDetectedBitness, "", fixtureDependencies(fixtureDependency("source", "1", ""))) + `</profiles>`
			root := fixtureProject("app", "1", osExtensionFixture+source+fixtureDependencies(fixtureDependency("library", "1", "")))
			result, trace := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": `<profiles>` + positive + negative + `</profiles>`, "source:1": "", "present:1": "", "absent:1": ""}, inventory.MavenEnvironment{OS: target})
			if result.Status != inventory.StatusPartial || !trace.exhaustive || !trace.boundariesComplete {
				t.Fatalf("failed detection must retain audit graphs and source selection: %s %+v %+v", result.Status, trace, result.AllDiagnostics())
			}
			assertScenarioPackages(t, result, [][]string{
				{"pkg:maven/fixture/source@1", "pkg:maven/fixture/library@1", "pkg:maven/fixture/present@1"},
				{"pkg:maven/fixture/source@1", "pkg:maven/fixture/library@1", "pkg:maven/fixture/absent@1"},
			})
			failure := false
			for _, issue := range result.AllDiagnostics() {
				failure = failure || issue.Code == "mvn_os_detection_failed" && issue.Incomplete() && len(issue.Evidence) >= 4
			}
			if !failure {
				t.Fatal("failed detection lost its configuration and extension proof")
			}
			view, err := result.ForScope(inventory.Scope{DirectOnly: true})
			if err != nil || view.Status != inventory.StatusPartial {
				t.Fatalf("scope hid failed session detection: %v %+v", err, view)
			}
		})
	}
}

func TestOSDetectionFailureWithoutPropertyUseIsStillPartial(t *testing.T) {
	root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
	result, trace := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "arm64"}})
	if result.Status != inventory.StatusPartial || !trace.boundariesComplete || len(scenarioPackages(result)) != 1 {
		t.Fatalf("native detection failure was hidden by unused properties: %s %+v", result.Status, result.AllDiagnostics())
	}
	assertScenarioPackages(t, result, [][]string{{"pkg:maven/fixture/library@1"}})
}

func TestOSActivationUnverifiedExtensionDoesNotProvePropertyPresenceOrAbsence(t *testing.T) {
	for _, test := range []struct {
		name, extension, core, descriptor string
		unknown                           bool
		properties                        map[string]string
	}{
		{name: "no extension"},
		{name: "inactive extension", extension: `<profiles><profile><id>unused</id>` + osExtensionFixture + `</profile></profiles>`},
		{name: "descriptor extension only", descriptor: osExtensionFixture},
		{name: "missing proof", extension: osExtensionFixture, unknown: true},
		{name: "unknown version", extension: strings.Replace(osExtensionFixture, "1.7.1", "1.7.2", 1), unknown: true},
		{name: "unknown participant", extension: `<build><extensions><extension><groupId>fixture</groupId><artifactId>unknown</artifactId><version>1</version></extension></extensions></build>`, unknown: true},
		{name: "unknown core participant", core: `<extensions><extension><groupId>fixture</groupId><artifactId>core</artifactId><version>1</version></extension></extensions>`, unknown: true},
		{name: "explicit user property", extension: osExtensionFixture, unknown: true, properties: map[string]string{osDetectedBitness: "64"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			positive := propertyProfile(osDetectedBitness, "", fixtureDependencies(fixtureDependency("present", "1", "")))
			negative := strings.Replace(propertyProfile("!"+osDetectedBitness, "", fixtureDependencies(fixtureDependency("absent", "1", ""))), "<id>target</id>", "<id>absent</id>", 1)
			models := remoteModels(map[string]string{"library:1": test.descriptor + `<packaging>pom</packaging><profiles>` + positive + negative + `</profiles>`, "present:1": "", "absent:1": ""})
			requests := map[string]int{}
			// Read the same POM first as a BOM, before session effects are known.
			root := fixtureProject("app", "1", test.extension+fixtureManagement(fixtureDependency("library", "1", `<type>pom</type><scope>import</scope>`))+fixtureDependencies(fixtureDependency("library", "1", "")))
			files := fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(root)}}
			if test.core != "" {
				files[".mvn/extensions.xml"] = &fstest.MapFile{Data: []byte(test.core)}
			}
			result, err := Resolve(context.Background(), files, ResolveOptions{Options: Options{Path: DefaultPath}, Environment: inventory.MavenEnvironment{JDK: "17", Properties: test.properties}, Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "fixture", URL: "https://repo.example.invalid"}}}, Fetch: func(_ context.Context, _ mavenrepo.Route, resource string) (io.ReadCloser, error) {
				requests[resource]++
				if body, exists := models[resource]; exists {
					return io.NopCloser(strings.NewReader(body)), nil
				}
				return nil, fs.ErrNotExist
			}}})
			if err != nil {
				t.Fatal(err)
			}
			want := [][]string{{"pkg:maven/fixture/library@1", "pkg:maven/fixture/absent@1"}}
			if len(test.properties) > 0 {
				want = [][]string{{"pkg:maven/fixture/library@1", "pkg:maven/fixture/present@1"}}
			} else if test.unknown {
				want = append(want, []string{"pkg:maven/fixture/library@1", "pkg:maven/fixture/present@1"})
			}
			assertScenarioPackages(t, result, want)
			if requests["fixture/library/1/library-1.pom"] != 1 {
				t.Fatalf("phase rebuild did not reuse frozen metadata: %+v", requests)
			}
			if (result.Status == inventory.StatusPartial) != test.unknown {
				t.Fatalf("unverified extension coverage was hidden: %s %+v", result.Status, result.AllDiagnostics())
			}
			for _, issue := range result.AllDiagnostics() {
				if issue.Code == diagnosticExtensionModelled {
					t.Fatal("unverified extension was reported as modelled")
				}
			}
		})
	}
}

func TestOSDetectionFailureDoesNotAssumeDetectedPropertyPresence(t *testing.T) {
	for _, property := range []string{osDetectedName, osDetectedArch, osDetectedBitness, osDetectedClassifier, osDetectedRelease, osDetectedReleaseVersion, osDetectedReleaseLikePrefix + "debian"} {
		t.Run(property, func(t *testing.T) {
			root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
			library := `<profiles>` + propertyProfile("!"+property, "", fixtureDependencies(fixtureDependency("leaf", "1", ""))) + `</profiles>`
			result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": library, "leaf:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Windows", Arch: "arm64"}})
			if result.Status != inventory.StatusPartial {
				t.Fatalf("failed detection was published as complete: %+v", result.AllDiagnostics())
			}
			assertScenarioPackages(t, result, [][]string{{"pkg:maven/fixture/library@1"}, {"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf@1"}})
		})
	}
}

func TestOSDetectionFailureKeepsExplicitDecisions(t *testing.T) {
	for _, test := range []struct {
		name        string
		environment inventory.MavenEnvironment
		active      bool
	}{
		{"explicit value", inventory.MavenEnvironment{Properties: map[string]string{osDetectedBitness: "64"}}, true},
		{"explicit other value", inventory.MavenEnvironment{Properties: map[string]string{osDetectedBitness: "32"}}, false},
		{"explicit profile", inventory.MavenEnvironment{Profiles: []string{"target"}}, true},
		{"explicit disabled profile", inventory.MavenEnvironment{Profiles: []string{"!target"}}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.environment.OS = inventory.MavenOS{Name: "Linux", Arch: "arm64"}
			root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
			library := `<profiles>` + propertyProfile(osDetectedBitness, "64", fixtureDependencies(fixtureDependency("leaf", "1", ""))) + `</profiles>`
			result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": library, "leaf:1": ""}, test.environment)
			if result.Status != inventory.StatusPartial || len(scenarioPackages(result)) != 1 || (len(resolvedVersions(result.Document, "leaf")) > 0) != test.active {
				t.Fatalf("explicit input was overridden: %+v %+v", scenarioPackages(result), result.AllDiagnostics())
			}
		})
	}
}

func TestOSDetectionFailureDoesNotReactivateSourceModules(t *testing.T) {
	positive := propertyProfile(osDetectedBitness, "", `<modules><module>forbidden</module></modules>`)
	negative := strings.Replace(propertyProfile("!"+osDetectedBitness, "", `<modules><module>selected</module></modules>`), "<id>target</id>", "<id>absent</id>", 1)
	root := fixtureProject("app", "1", osExtensionFixture+`<packaging>pom</packaging><profiles>`+positive+negative+`</profiles>`)
	child := fixtureProject("selected", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
	library := `<profiles>` + propertyProfile("!"+osDetectedBitness, "", fixtureDependencies(fixtureDependency("leaf", "1", ""))) + `</profiles>`
	result, trace := resolveOSFixture(t, map[string]string{"pom.xml": root, "selected/pom.xml": child}, map[string]string{"library:1": library, "leaf:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "arm64"}})
	if result.Status != inventory.StatusPartial || !trace.boundariesComplete || len(trace.modules) != 2 || len(trace.completed) != 2 {
		t.Fatalf("failed late detection changed source selection: %+v %+v", trace, result.AllDiagnostics())
	}
	for _, module := range trace.modules {
		if module != "pom.xml" && module != "selected/pom.xml" {
			t.Fatalf("source profile was reactivated: %s", module)
		}
	}
}

func TestOSDetectionFailureKeepsConditionalVersionAndRebuildsBOMView(t *testing.T) {
	library := `<packaging>pom</packaging><properties><leaf.version>1</leaf.version></properties>` + fixtureDependencies(fixtureDependency("leaf", "${leaf.version}", "")) + `<profiles>` + propertyProfile(osDetectedBitness, "64", `<properties><leaf.version>2</leaf.version></properties>`) + `</profiles>`
	root := fixtureProject("app", "1", osExtensionFixture+fixtureManagement(fixtureDependency("library", "1", `<type>pom</type><scope>import</scope>`))+fixtureDependencies(fixtureDependency("library", "1", "")))
	result, trace := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": library, "leaf:1": "", "leaf:2": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Windows", Arch: "arm64"}})
	if result.Status != inventory.StatusPartial || !trace.boundariesComplete {
		t.Fatalf("failed detection status/phase lost: %+v %+v", trace, result.AllDiagnostics())
	}
	assertScenarioPackages(t, result, [][]string{{"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf@1"}, {"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf@2"}})
}
