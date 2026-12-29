package maven

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

// Complex model regressions preserve the native engines' expected semantics,
// while executing only scago over an isolated source FS and HTTP repository.
func resolveComplex(t *testing.T, sources map[string]string, models map[string]string, environment inventory.MavenEnvironment) inventory.Result {
	t.Helper()
	return resolveComplexOptions(t, sources, models, ResolveOptions{Environment: environment})
}

func resolveComplexOptions(t *testing.T, sources map[string]string, models map[string]string, options ResolveOptions) inventory.Result {
	t.Helper()
	files := fstest.MapFS{}
	for filename, body := range sources {
		files[filename] = &fstest.MapFile{Data: []byte(body)}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, ok := models[strings.TrimPrefix(req.URL.Path, "/")]
		if !ok {
			http.NotFound(w, req)
			return
		}
		fmt.Fprint(w, body)
	}))
	defer server.Close()
	options.Repository = Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "controlled", URL: server.URL}}}, Fetch: mavenrepo.HTTPFetcher(server.Client())}
	options.Versions = func(context.Context, string, string) ([]string, error) { return []string{"1", "2", "3"}, nil }
	result, err := Resolve(context.Background(), files, options)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded inventory.Result
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func remoteModels(bodies map[string]string) map[string]string {
	result := map[string]string{}
	for gav, body := range bodies {
		parts := strings.Split(gav, ":")
		a := Artifact{Group: "fixture", Name: parts[0], Version: parts[1]}
		result[a.pomPath(a.Version)] = fixtureProject(a.Name, a.Version, body)
	}
	return result
}

func TestChildConditionalPropertyFallsBackToParent(t *testing.T) {
	parent := fixtureProject("parent", "1", `<properties><selected>1</selected></properties>`)
	child := `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>child</artifactId><profiles><profile><id>target</id><activation><os><name>Linux</name></os></activation><properties><selected>2</selected></properties></profile></profiles>` + fixtureDependencies(fixtureDependency("target", "${selected}", "")) + `</project>`
	for _, test := range []struct {
		name     string
		os       inventory.MavenOS
		versions []string
	}{{"unknown", inventory.MavenOS{}, []string{"1", "2"}}, {"known false", inventory.MavenOS{Name: "Windows"}, []string{"1"}}, {"known true", inventory.MavenOS{Name: "Linux"}, []string{"2"}}} {
		t.Run(test.name, func(t *testing.T) {
			result := resolveComplex(t, map[string]string{"pom.xml": parent[:len(parent)-len("</project>")] + `<modules><module>child</module></modules></project>`, "child/pom.xml": child}, remoteModels(map[string]string{"target:1": "", "target:2": ""}), inventory.MavenEnvironment{JDK: "17", OS: test.os})
			if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "target"), test.versions) {
				t.Fatalf("status=%s versions=%v diagnostics=%+v", result.Status, resolvedVersions(result.Document, "target"), result.AllDiagnostics())
			}
		})
	}
}

func TestInheritedDependencyKeysUseEffectiveIdentity(t *testing.T) {
	parentBody := `<properties><library.group>fixture</library.group></properties><dependencies><dependency><groupId>${library.group}</groupId><artifactId>target</artifactId><version>2</version><scope>runtime</scope><optional>true</optional><exclusions><exclusion><groupId>fixture</groupId><artifactId>excluded</artifactId></exclusion></exclusions></dependency></dependencies>`
	root := `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><artifactId>child</artifactId>` + fixtureDependencies(fixtureDependency("target", "", `<optional>false</optional>`)) + `</project>`
	result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"parent:1": parentBody, "target:2": fixtureDependencies(fixtureDependency("leaf", "1", "") + fixtureDependency("excluded", "1", "")), "leaf:1": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "target"), []string{"2"}) || len(result.Document.Components) != 2 {
		t.Fatalf("status=%s target=%v components=%d diagnostics=%+v", result.Status, resolvedVersions(result.Document, "target"), len(result.Document.Components), result.AllDiagnostics())
	}
	for _, c := range result.Document.Components {
		if c.Name == "target" {
			if len(c.Declarations) != 1 {
				t.Fatalf("parent/child identity duplicated: %+v", c.Declarations)
			}
			d := c.Declarations[0]
			if d.Version != "" || d.Optional == nil || *d.Optional || d.EffectiveScope != scopeRuntime || len(d.Exclusions) != 1 {
				t.Fatalf("inheritance lost declaration/merged fields: %+v", d)
			}
		}
	}
}

func TestReactorBOMIsAvailableBeforeConsumerModelBuild(t *testing.T) {
	root := fixtureProject("root", "1", `<packaging>pom</packaging><modules><module>consumer</module><module>bom</module></modules>`)
	consumer := fixtureProject("consumer", "1", fixtureManagement(fixtureDependency("bom", "1", `<scope>import</scope><type>pom</type>`))+fixtureDependencies(fixtureDependency("target", "", "")))
	bom := fixtureProject("bom", "1", fixtureManagement(fixtureDependency("target", "2", "")))
	result := resolveComplex(t, map[string]string{"pom.xml": root, "consumer/pom.xml": consumer, "bom/pom.xml": bom}, remoteModels(map[string]string{"target:2": fixtureDependencies(fixtureDependency("leaf", "1", "")), "leaf:1": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "target"), []string{"2"}) || len(result.Document.ProjectComponents) != 3 || len(result.Document.Relations) != 2 {
		t.Fatalf("status=%s target=%v projects=%d relations=%d diagnostics=%+v", result.Status, resolvedVersions(result.Document, "target"), len(result.Document.ProjectComponents), len(result.Document.Relations), result.AllDiagnostics())
	}
}

func TestDuplicateReactorGAVNeverSelectsSourceOrder(t *testing.T) {
	for _, modules := range []string{`<module>a</module><module>b</module><module>consumer</module>`, `<module>b</module><module>a</module><module>consumer</module>`} {
		t.Run(modules, func(t *testing.T) {
			root := fixtureProject("root", "1", `<modules>`+modules+`</modules>`)
			consumer := fixtureProject("consumer", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
			result := resolveComplex(t, map[string]string{"pom.xml": root, "a/pom.xml": fixtureProject("library", "1", fixtureDependencies(fixtureDependency("one", "1", ""))), "b/pom.xml": fixtureProject("library", "1", fixtureDependencies(fixtureDependency("two", "1", ""))), "consumer/pom.xml": consumer}, remoteModels(map[string]string{"one:1": "", "two:1": ""}), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusPartial {
				t.Fatalf("ambiguous reactor reported %s", result.Status)
			}
			consumerNode, nodes := "", map[string]string{}
			for _, n := range result.Document.Nodes {
				nodes[n.ID] = n.Context[contextModule]
				if n.Project && n.Context[contextModule] == "consumer/pom.xml" {
					consumerNode = n.ID
				}
			}
			if consumerNode == "" {
				t.Fatal("consumer project lost")
			}
			consumerEdges := 0
			for _, edge := range result.Document.Relations {
				if nodes[edge.From] == "consumer/pom.xml" {
					consumerEdges++
				}
			}
			if consumerEdges != 1 {
				t.Fatalf("consumer borrowed an ambiguous module's descendants: edges=%d", consumerEdges)
			}
			for _, d := range result.AllDiagnostics() {
				if d.Code == "mvn_reactor_ambiguous" {
					return
				}
			}
			t.Fatalf("no explicit ambiguity diagnostic: %+v", result.AllDiagnostics())
		})
	}
}

func TestReactorParentPropertiesDiscoverNestedModule(t *testing.T) {
	root := fixtureProject("root", "1", `<modules><module>consumer</module><module>parent</module></modules>`)
	consumer := `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><artifactId>consumer</artifactId><modules><module>${module.path}</module></modules></project>`
	parent := fixtureProject("parent", "1", `<properties><module.path>nested</module.path></properties>`)
	nested := fixtureProject("nested", "1", fixtureDependencies(fixtureDependency("target", "2", "")))
	result := resolveComplex(t, map[string]string{"pom.xml": root, "consumer/pom.xml": consumer, "parent/pom.xml": parent, "consumer/nested/pom.xml": nested}, remoteModels(map[string]string{"target:2": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.ProjectComponents) != 4 || !reflect.DeepEqual(resolvedVersions(result.Document, "target"), []string{"2"}) {
		t.Fatalf("status=%s projects=%d target=%v diagnostics=%+v", result.Status, len(result.Document.ProjectComponents), resolvedVersions(result.Document, "target"), result.AllDiagnostics())
	}
}

func TestBOMOrderingAndInheritedManagementKeys(t *testing.T) {
	for _, test := range []struct{ name, childManagement, want string }{
		{"inherited interpolated key", fixtureDependency("target", "3", ""), "3"},
		{"first imported BOM wins", fixtureDependency("bom-one", "1", `<type>pom</type><scope>import</scope>`) + fixtureDependency("bom-two", "1", `<type>pom</type><scope>import</scope>`), "1"},
		{"direct management wins imports", fixtureDependency("bom-one", "1", `<type>pom</type><scope>import</scope>`) + fixtureDependency("target", "3", ""), "3"},
	} {
		t.Run(test.name, func(t *testing.T) {
			parentManagement := ""
			if test.name == "inherited interpolated key" {
				parentManagement = `<properties><library.group>fixture</library.group></properties><dependencyManagement><dependencies><dependency><groupId>${library.group}</groupId><artifactId>target</artifactId><version>2</version><scope>runtime</scope></dependency></dependencies></dependencyManagement>`
			}
			root := `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><artifactId>app</artifactId>` + fixtureManagement(test.childManagement) + fixtureDependencies(fixtureDependency("target", "", "")) + `</project>`
			models := remoteModels(map[string]string{"parent:1": parentManagement, "bom-one:1": fixtureManagement(fixtureDependency("target", "1", "")), "bom-two:1": fixtureManagement(fixtureDependency("target", "2", "")), "target:1": "", "target:2": "", "target:3": ""})
			result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "target"), []string{test.want}) {
				t.Fatalf("status=%s target=%v diagnostics=%+v", result.Status, resolvedVersions(result.Document, "target"), result.AllDiagnostics())
			}
			if test.name == "inherited interpolated key" && result.Document.Components[0].Declarations[0].EffectiveScope != scopeRuntime {
				t.Fatal("inherited management scope lost")
			}
		})
	}
}

func TestCyclicBOMKeepsKnownManagement(t *testing.T) {
	root := fixtureProject("app", "1", fixtureManagement(fixtureDependency("bom-one", "1", `<type>pom</type><scope>import</scope>`))+fixtureDependencies(fixtureDependency("target", "", "")))
	models := remoteModels(map[string]string{"bom-one:1": fixtureManagement(fixtureDependency("target", "2", "") + fixtureDependency("bom-two", "1", `<type>pom</type><scope>import</scope>`)), "bom-two:1": fixtureManagement(fixtureDependency("bom-one", "1", `<type>pom</type><scope>import</scope>`)), "target:2": ""})
	result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusPartial || !reflect.DeepEqual(resolvedVersions(result.Document, "target"), []string{"2"}) {
		t.Fatalf("status=%s target=%v", result.Status, resolvedVersions(result.Document, "target"))
	}
	for _, d := range result.AllDiagnostics() {
		if d.Code == diagnosticModelCycle {
			return
		}
	}
	t.Fatal("BOM cycle reason lost")
}

func TestExtensionDefaultProfileSuppression(t *testing.T) {
	root := fixtureProject("app", "1", `<profiles><profile><id>default-extension</id><activation><activeByDefault>true</activeByDefault></activation><build><extensions><extension><groupId>fixture</groupId><artifactId>extension</artifactId><version>1</version></extension></extensions></build></profile><profile><id>other</id><activation><os><name>Linux</name></os></activation></profile></profiles>`+fixtureDependencies(fixtureDependency("target", "1", "")))
	for _, test := range []struct {
		name   string
		os     inventory.MavenOS
		status string
		nodes  int
	}{{"unknown", inventory.MavenOS{}, inventory.StatusPartial, 4}, {"extension suppressed", inventory.MavenOS{Name: "Linux"}, inventory.StatusComplete, 2}, {"extension active", inventory.MavenOS{Name: "Windows"}, inventory.StatusPartial, 2}} {
		t.Run(test.name, func(t *testing.T) {
			result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"target:1": ""}), inventory.MavenEnvironment{JDK: "17", OS: test.os})
			if result.Status != test.status || len(result.Document.Nodes) != test.nodes {
				t.Fatalf("status=%s nodes=%d diagnostics=%+v", result.Status, len(result.Document.Nodes), result.AllDiagnostics())
			}
		})
	}
}

func TestDependencyCycleReturningToProjectRoot(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
	models := remoteModels(map[string]string{"library:1": fixtureDependencies(fixtureDependency("app", "1", ""))})
	result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusPartial || len(result.Document.Components) != 1 || len(result.Document.Nodes) != 2 || len(result.Document.Relations) != 1 {
		t.Fatalf("cycle duplicated the project: status=%s components=%d nodes=%d relations=%d", result.Status, len(result.Document.Components), len(result.Document.Nodes), len(result.Document.Relations))
	}
	if len(result.Document.Declarations) != 1 || result.Document.Declarations[0].Reason != reasonDependencyCycle || result.Document.Declarations[0].Version != "1" {
		t.Fatal("cyclic declaration evidence lost")
	}
	for _, d := range result.AllDiagnostics() {
		if d.Code == diagnosticDependencyCycle {
			return
		}
	}
	t.Fatal("dependency cycle reason lost")
}

func TestProjectGAWithDifferentVersionIsNotCycle(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
	models := remoteModels(map[string]string{"library:1": fixtureDependencies(fixtureDependency("app", "2", "")), "app:2": ""})
	result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.Nodes) != 3 || !reflect.DeepEqual(resolvedVersions(result.Document, "app"), []string{"2"}) {
		t.Fatalf("status=%s nodes=%d app=%v", result.Status, len(result.Document.Nodes), resolvedVersions(result.Document, "app"))
	}
}

func TestTransitiveProfileGraphsStayIndependent(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
	library := `<properties><selected>1</selected></properties><profiles><profile><id>linux</id><activation><os><name>Linux</name></os></activation><properties><selected>2</selected></properties></profile></profiles>` + fixtureDependencies(fixtureDependency("target", "${selected}", ""))
	result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"library:1": library, "target:1": "", "target:2": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "target"), []string{"1", "2"}) || len(result.Document.Nodes) != 6 || len(result.Document.Relations) != 4 {
		t.Fatalf("status=%s target=%v nodes=%d relations=%d", result.Status, resolvedVersions(result.Document, "target"), len(result.Document.Nodes), len(result.Document.Relations))
	}
	nodes := map[string]string{}
	for _, n := range result.Document.Nodes {
		nodes[n.ID] = n.Context[contextScenario]
	}
	for _, edge := range result.Document.Relations {
		if nodes[edge.From] == "" || nodes[edge.From] != nodes[edge.To] {
			t.Fatal("relation crossed mutually exclusive target conditions")
		}
	}
}

func TestImportedBOMPropertiesRemainInBOMContext(t *testing.T) {
	root := fixtureProject("app", "1", `<properties><selected>3</selected></properties>`+fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))+fixtureDependencies(fixtureDependency("target", "", "")))
	bom := `<properties><selected>2</selected></properties>` + fixtureManagement(fixtureDependency("target", "${selected}", ""))
	result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"bom:1": bom, "target:2": "", "target:3": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "target"), []string{"2"}) {
		t.Fatalf("BOM properties were reinterpreted by importer: status=%s target=%v", result.Status, resolvedVersions(result.Document, "target"))
	}
}

func TestUnknownExtensionProfileProducesSeparateCoverage(t *testing.T) {
	root := fixtureProject("app", "1", `<profiles><profile><id>extension</id><activation><os><name>Linux</name></os></activation><build><extensions><extension><groupId>fixture</groupId><artifactId>extension</artifactId><version>1</version></extension></extensions></build></profile></profiles>`+fixtureDependencies(fixtureDependency("target", "1", "")))
	result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"target:1": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusPartial {
		t.Fatalf("unknown extension effect ignored: %+v", result)
	}
	var found bool
	for _, d := range result.AllDiagnostics() {
		found = found || d.Code == diagnosticUnsupportedExtension && d.Profile == "extension"
	}
	if !found || len(result.Document.Nodes) != 4 {
		t.Fatalf("extension branch/evidence lost: nodes=%d diagnostics=%+v", len(result.Document.Nodes), result.AllDiagnostics())
	}
}

// Guava has independent futures/ and android/ POMs outside the selected reactor.
// Directory-wide root discovery must not reclassify a real external dependency
// as a project and remove it from the dependency inventory.
func TestUnselectedPOMDoesNotHideExternalComponent(t *testing.T) {
	root := fixtureProject("app", "1", `<modules><module>core</module></modules>`)
	child := fixtureProject("core", "1", fixtureDependencies(fixtureDependency("failureaccess", "1.0.2", "")))
	orphan := fixtureProject("failureaccess", "1.0.2", fixtureDependencies(fixtureDependency("unselected-only", "1", "")))
	result := resolveComplex(t, map[string]string{"pom.xml": root, "core/pom.xml": child, "futures/failureaccess/pom.xml": orphan}, remoteModels(map[string]string{"failureaccess:1.0.2": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.ProjectComponents) != 2 || len(result.Document.Components) != 1 || result.Document.Components[0].PURL != "pkg:maven/fixture/failureaccess@1.0.2" {
		t.Fatalf("unselected project affected reactor inventory: %+v", result)
	}
}

// Reduced from commons-parent:42 animal-sniffer, observed in the untouched
// engines' public Guava results. Signature properties affect only build-plugin
// configuration; the target graph never reads them.
func TestUnknownAnimalSnifferProfileDoesNotInvalidateDependencyGraph(t *testing.T) {
	profile := `<profiles><profile><id>animal-sniffer</id><activation><file><missing>src/site/resources/profile.noanimal</missing></file></activation><properties><animal-sniffer.signature>java${javaTarget.majorVersion}${javaTarget.minorVersion}</animal-sniffer.signature></properties><build><plugins><plugin><groupId>org.codehaus.mojo</groupId><artifactId>animal-sniffer-maven-plugin</artifactId><version>1.23</version><configuration><signature><groupId>org.codehaus.mojo.signature</groupId><artifactId>${animal-sniffer.signature}</artifactId><version>1.0</version></signature></configuration></plugin></plugins></build></profile></profiles>`
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("target", "1", "")))
	result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"target:1": profile}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.Nodes) != 2 || len(result.Document.Components) != 1 {
		t.Fatalf("build-only property introduced graph uncertainty: %+v", result.AllDiagnostics())
	}
}

func TestBuildCompilerProfileDoesNotRequireActivationForDependencyGraph(t *testing.T) {
	// commons-parent:58 contains this malformed JDK range, but its sole property
	// is consumed by compiler configuration, never by dependency coordinates.
	profile := `<profiles><profile><id>jdk9-compiler</id><activation><jdk>[9</jdk></activation><properties><maven.compiler.release>${commons.compiler.release}</maven.compiler.release></properties></profile></profiles>`
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("target", "1", "")))
	result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"target:1": profile}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.Nodes) != 2 || len(result.Document.Components) != 1 {
		t.Fatalf("build compiler property introduced graph uncertainty: %+v", result.AllDiagnostics())
	}
}
