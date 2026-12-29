package maven

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

const osExtensionFixture = `<build><extensions><extension><groupId>kr.motd.maven</groupId><artifactId>os-maven-plugin</artifactId><version>1.7.1</version></extension></extensions></build>`

func resolveOSFixture(t *testing.T, files, bodies map[string]string, environment inventory.MavenEnvironment) (inventory.Result, moduleSelectionTrace) {
	t.Helper()
	if environment.JDK == "" {
		environment.JDK = "17"
	}
	models := remoteModels(bodies)
	options, err := prepareResolution(ResolveOptions{Options: Options{Path: DefaultPath}, Environment: environment, Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "fixture", URL: "https://repo.example.invalid"}}}, Fetch: func(_ context.Context, _ mavenrepo.Route, resource string) (io.ReadCloser, error) {
		if value, ok := models[resource]; ok {
			return io.NopCloser(strings.NewReader(value)), nil
		}
		return nil, fs.ErrNotExist
	}}})
	if err != nil {
		t.Fatal(err)
	}
	sources := fstest.MapFS{}
	for name, body := range files {
		sources[name] = &fstest.MapFile{Data: []byte(body)}
	}
	shared := newProjectSources(sources, options)
	// The byte verifier is covered independently. Reuse a task-local accepted
	// proof here to exercise session semantics without published binaries.
	shared.extensionArtifacts = map[string]extensionProof{}
	for _, capability := range reviewedExtensions() {
		if capability.effect != extensionSessionInterpolation {
			continue
		}
		jar := sourceReference(capability.artifact.gav()+jarExtension, capability.jarSHA, options.Origin)
		jar.NodeID = capability.descriptor
		shared.extensionArtifacts[capability.proofKey(options.Repository.Settings)] = extensionProof{evidence: []inventory.Reference{sourceReference(capability.artifact.gav(), capability.pomSHA, options.Origin), jar}}
	}
	targets, err := mavenversion.Targets(environment.JDK, environment.JDKPolicy)
	if err != nil {
		t.Fatal(err)
	}
	result, trace, err := resolveGraphs(context.Background(), shared, options, targets)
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
	return decoded, trace
}

func TestOSSessionDependencyTransformation(t *testing.T) {
	for _, target := range []struct{ name, arch, classifier string }{
		{"Linux", "amd64", "linux-x86_64"}, {"Mac OS X", "aarch64", "osx-aarch_64"}, {"Windows 11", "x86", "windows-x86_32"},
	} {
		t.Run(target.classifier, func(t *testing.T) {
			body := `<properties><native.version>${os.detected.name}</native.version></properties>` + osExtensionFixture + fixtureDependencies(fixtureDependency("native", "${native.version}", `<classifier>${os.detected.classifier}</classifier><exclusions><exclusion><groupId>fixture</groupId><artifactId>${os.detected.arch}</artifactId></exclusion></exclusions>`))
			name, arch := strings.SplitN(target.classifier, "-", 2)[0], strings.SplitN(target.classifier, "-", 2)[1]
			result, trace := resolveOSFixture(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, map[string]string{"native:" + name: fixtureDependencies(fixtureDependency(arch, "1", "") + fixtureDependency("kept", "1", "")), arch + ":1": "", "kept:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: target.name, Arch: target.arch}})
			if result.Status != inventory.StatusPartial || !trace.boundariesComplete || len(result.Document.Components) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "native"), []string{name}) || len(resolvedVersions(result.Document, arch)) != 0 {
				t.Fatalf("late interpolation/exclusion failed: status=%s components=%+v diagnostics=%+v", result.Status, result.Document.Components, result.AllDiagnostics())
			}
			invalid := false
			for _, issue := range result.AllDiagnostics() {
				invalid = invalid || issue.Code == diagnosticInvalidModel && issue.Message == osModelVersionMessage
			}
			if !invalid {
				t.Fatal("native Maven's pre-participant version rejection was hidden")
			}
			found := false
			for _, node := range result.Document.Nodes {
				if strings.Contains(node.OriginalRef, "native:") && strings.HasSuffix(node.OriginalRef, ":"+target.classifier) {
					found = true
				}
			}
			if !found {
				t.Fatal("native artifact classifier lost")
			}
			proofs := map[string]bool{}
			declarations := append([]inventory.Declaration(nil), result.Document.Declarations...)
			for _, component := range result.Document.Components {
				declarations = append(declarations, component.Declarations...)
			}
			for _, declaration := range declarations {
				for _, proof := range declaration.Evidence {
					if proof.Location != nil {
						proofs[proof.Location.Path+"#"+proof.NodeID] = true
					}
				}
			}
			if !proofs["pom.xml#properties/native.version"] || !proofs[inventory.FlagMavenEnvironment+"#maven/os"] || !proofs["kr.motd.maven:os-maven-plugin:1.7.1.jar#"+capabilityElement] {
				t.Fatalf("dependency transformation evidence lost: %+v", proofs)
			}
		})
	}
}

func TestOSSessionActualImpactAndMissingFacts(t *testing.T) {
	for _, test := range []struct {
		name, body  string
		environment inventory.MavenEnvironment
		partial     bool
	}{
		{"build only", osExtensionFixture + `<properties><tool>${os.detected.bitness}</tool></properties>`, inventory.MavenEnvironment{}, false},
		{"unused management", osExtensionFixture + fixtureManagement(fixtureDependency("unused", "${os.detected.bitness}", "")), inventory.MavenEnvironment{}, false},
		{"missing target", osExtensionFixture + fixtureDependencies(fixtureDependency("native", "1", `<classifier>${os.detected.classifier}</classifier>`)), inventory.MavenEnvironment{}, true},
		{"bitness is JVM fact", osExtensionFixture + fixtureDependencies(fixtureDependency("native", "1", `<classifier>${os.detected.bitness}</classifier>`)), inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}}, true},
		{"linux release unknown", osExtensionFixture + fixtureDependencies(fixtureDependency("native", "1", `<classifier>${os.detected.release}</classifier>`)), inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}}, true},
		{"linux classifier likes", `<properties><os.detection.classifierWithLikes>debian,rhel</os.detection.classifierWithLikes></properties>` + osExtensionFixture + fixtureDependencies(fixtureDependency("native", "1", `<classifier>${os.detected.classifier}</classifier>`)), inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}}, true},
		{"version is not late dictionary", osExtensionFixture + fixtureDependencies(fixtureDependency("native", "1", `<classifier>${os.detected.version}</classifier>`)), inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Windows", Arch: "amd64", Version: "10.0"}}, true},
		{"preexpanded user value wins", osExtensionFixture + fixtureDependencies(fixtureDependency("native", "1", `<classifier>${os.detected.classifier}</classifier>`)), inventory.MavenEnvironment{Properties: map[string]string{osDetectedClassifier: "custom"}}, false},
		{"inactive extension", `<profiles><profile><id>unused</id>` + osExtensionFixture + `</profile></profiles>` + fixtureDependencies(fixtureDependency("native", "1", "")), inventory.MavenEnvironment{}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, trace := resolveOSFixture(t, map[string]string{"pom.xml": fixtureProject("app", "1", test.body)}, map[string]string{"native:1": ""}, test.environment)
			gap := false
			for _, issue := range result.AllDiagnostics() {
				gap = gap || issue.Code == diagnosticOSPropertyUnknown && issue.Incomplete()
			}
			if gap != test.partial || (result.Status == inventory.StatusPartial) != test.partial || !trace.boundariesComplete {
				t.Fatalf("impact/selection mismatch: status=%s trace=%+v diagnostics=%+v", result.Status, trace, result.AllDiagnostics())
			}
		})
	}
}

func TestOSSessionLaterParticipantAndDescriptorPhase(t *testing.T) {
	root := fixtureProject("app", "1", `<packaging>pom</packaging><modules><module>first</module><module>later</module></modules>`)
	first := fixtureProject("first", "1", fixtureManagement(fixtureDependency("native", "2", `<classifier>${os.detected.classifier}</classifier>`))+fixtureDependencies(fixtureDependency("native", "", `<classifier>${os.detected.classifier}</classifier>`)+fixtureDependency("library", "1", ""))+`<profiles><profile><id>must-stay-inactive</id><activation><property><name>os.detected.name</name><value>linux</value></property></activation><dependencies>`+fixtureDependency("forbidden", "1", "")+`</dependencies></profile></profiles>`)
	later := fixtureProject("later", "1", osExtensionFixture)
	library := `<properties><selected>${os.detected.classifier}</selected></properties>` + fixtureDependencies(fixtureDependency("remote", "1", `<classifier>${selected}</classifier>`)) + `<profiles><profile><id>descriptor-system-property</id><activation><property><name>os.detected.name</name><value>linux</value></property></activation><dependencies>` + fixtureDependency("activated", "1", "") + `</dependencies></profile></profiles>`
	result, trace := resolveOSFixture(t, map[string]string{"pom.xml": root, "first/pom.xml": first, "later/pom.xml": later}, map[string]string{"native:2": "", "library:1": library, "remote:1": "", "activated:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}})
	if result.Status != inventory.StatusComplete || !trace.boundariesComplete || len(result.Document.Components) != 4 || !reflect.DeepEqual(resolvedVersions(result.Document, "native"), []string{"2"}) || len(resolvedVersions(result.Document, "forbidden")) != 0 || len(resolvedVersions(result.Document, "activated")) != 1 {
		t.Fatalf("session/descriptor phases failed: %+v %+v", result.Document.Components, result.AllDiagnostics())
	}
	for _, node := range result.Document.Nodes {
		if strings.Contains(node.OriginalRef, ":native:") || strings.Contains(node.OriginalRef, ":remote:") {
			if !strings.HasSuffix(node.OriginalRef, ":linux-x86_64") {
				t.Fatalf("untransformed earlier/remote dependency: %+v", node)
			}
		}
	}
}

func TestOSNormalizationReviewedAliases(t *testing.T) {
	for input, want := range map[string]string{"OS/400": "os400", "OS4000": "", "HP-UX": "hpux", "Solaris": "sunos", "Darwin": "", "Windows 11": "windows"} {
		if got := detectedOS(input); got != want {
			t.Errorf("OS %q=%q want %q", input, got, want)
		}
	}
	for input, want := range map[string]string{"x86_64": "x86_64", "ARM64": "", "aarch64": "aarch_64", "ppc64le": "ppcle_64", "riscv32": "riscv", "loongarch64": "loongarch_64", "unknown": ""} {
		if got := detectedArch(input); got != want {
			t.Errorf("arch %q=%q want %q", input, got, want)
		}
	}
}

func TestOSSessionPreservesModelPhaseAndOwnership(t *testing.T) {
	ref := sourceReference("pom.xml", "snapshot", inventory.Origin{})
	model := &effectiveModel{artifact: Artifact{Group: "fixture", Name: "app", Version: "1"}, reference: ref, properties: map[string]*modelProperty{}, management: map[string]*managementEntry{}}
	model.dependencies = declarations([]Dependency{{Coordinate: artifactCoordinate(Artifact{Group: "fixture", Name: "native", Version: "1"}), Type: Field{Value: "${os.detected.name}"}, Scope: Field{Value: "${os.detected.name}"}, Optional: Field{Value: "${os.detected.name}"}, Classifier: Field{Value: "${os.detected.classifier}"}, SystemPath: Field{Value: "/${os.detected.name}/native.jar"}, Exclusions: []Coordinate{{GroupID: Field{Value: "fixture"}, ArtifactID: Field{Value: "${os.detected.arch}"}}}}}, ref, "dependencies")
	session := &osSession{presence: propertyPresent, properties: map[string]*modelProperty{osDetectedName: {value: "linux"}, osDetectedArch: {value: "x86_64"}, osDetectedClassifier: {value: "linux-x86_64"}}}
	before, err := json.Marshal(model.dependencies[0].value)
	if err != nil {
		t.Fatal(err)
	}
	transformed := session.transformModel(model)
	after, err := json.Marshal(model.dependencies[0].value)
	if err != nil {
		t.Fatal(err)
	}
	dep := transformed.dependencies[0].value
	if string(before) != string(after) || text(dep.Type) != "${os.detected.name}" || text(dep.Scope) != "${os.detected.name}" || text(dep.Optional) != "${os.detected.name}" || text(dep.Classifier) != "linux-x86_64" || text(dep.SystemPath) != "/linux/native.jar" || text(dep.Exclusions[0].ArtifactID) != "x86_64" {
		t.Fatalf("phase or caller ownership lost: before=%s after=%s transformed=%+v", before, after, dep)
	}
}

func TestOSSessionDoesNotReinjectLateManagement(t *testing.T) {
	body := osExtensionFixture + fixtureManagement(fixtureDependency("native", "2", `<classifier>${os.detected.classifier}</classifier>`)) + fixtureDependencies(fixtureDependency("native", "", `<classifier>windows-x86_64</classifier>`))
	result, _ := resolveOSFixture(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, map[string]string{"native:2": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Windows", Arch: "amd64"}})
	if result.Status != inventory.StatusPartial || reflect.DeepEqual(resolvedVersions(result.Document, "native"), []string{"2"}) {
		t.Fatal("late classifier collision incorrectly injected a model-phase managed version")
	}
}

func TestOSSessionDescriptorPrecedenceAndOmittedEdges(t *testing.T) {
	for _, test := range []struct {
		name, properties, extra, classifier string
		components                          int
	}{
		{"system default", "", "", "windows-x86_64", 2},
		{"descriptor property wins", `<properties><os.detected.classifier>custom</os.detected.classifier></properties>`, "", "custom", 2},
		{"optional missing fact omitted", "", `<optional>true</optional>`, "", 1},
		{"test missing fact omitted", "", `<scope>test</scope>`, "", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			classifier := "${os.detected.classifier}"
			if test.extra != "" {
				classifier = "${os.detected.release}"
			}
			root := osExtensionFixture + fixtureDependencies(fixtureDependency("library", "1", ""))
			library := test.properties + fixtureDependencies(fixtureDependency("remote", "1", `<classifier>`+classifier+`</classifier>`+test.extra))
			result, _ := resolveOSFixture(t, map[string]string{"pom.xml": fixtureProject("app", "1", root)}, map[string]string{"library:1": library, "remote:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Windows", Arch: "amd64"}})
			if result.Status != inventory.StatusComplete || len(result.Document.Components) != test.components {
				t.Fatalf("descriptor precedence/eligibility failed: %s %+v", result.Status, result.AllDiagnostics())
			}
			for _, node := range result.Document.Nodes {
				if strings.Contains(node.OriginalRef, ":remote:") && !strings.HasSuffix(node.OriginalRef, ":"+test.classifier) {
					t.Fatalf("descriptor property precedence lost: %+v", node)
				}
			}
		})
	}
}

func TestOSSessionBuildOnlyLikesDoNotExploreTargets(t *testing.T) {
	root := osExtensionFixture + `<profiles><profile><id>distribution</id><activation><os><version>unknown-target-version</version></os></activation><properties><os.detection.classifierWithLikes>debian</os.detection.classifierWithLikes></properties></profile></profiles>`
	result, trace := resolveOSFixture(t, map[string]string{"pom.xml": fixtureProject("app", "1", root)}, nil, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}})
	if result.Status != inventory.StatusComplete || len(trace.completed) != 1 {
		t.Fatalf("build-only classifier configuration explored unused targets: %+v", trace)
	}
}

func TestOSClassifierLikesPropertyScopes(t *testing.T) {
	for _, test := range []struct {
		name, project, user string
		partial             bool
	}{
		{"empty user", "", "", false},
		{"empty project beats user", `<properties><os.detection.classifierWithLikes></os.detection.classifierWithLikes></properties>`, "debian", false},
		{"project beats empty user", `<properties><os.detection.classifierWithLikes>debian</os.detection.classifierWithLikes></properties>`, "", true},
		{"user likes", "", "debian", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := test.project + osExtensionFixture + fixtureDependencies(fixtureDependency("native", "1", `<classifier>${os.detected.classifier}</classifier>`))
			result, _ := resolveOSFixture(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, map[string]string{"native:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}, Properties: map[string]string{osClassifierWithLikes: test.user}})
			if (result.Status == inventory.StatusPartial) != test.partial {
				t.Fatalf("project/user property priority lost: %s %+v", result.Status, result.AllDiagnostics())
			}
		})
	}
}

func TestOSSessionRejectsUnrecognizedExplicitTarget(t *testing.T) {
	body := osExtensionFixture + fixtureDependencies(fixtureDependency("native", "1", `<classifier>${os.detected.name}</classifier>`))
	result, _ := resolveOSFixture(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, map[string]string{"native:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "arm64"}})
	if result.Status != inventory.StatusPartial {
		t.Fatal("unrecognized plugin arch spelling incorrectly authorized a late transformation")
	}
}

func TestOSSessionRebuildsPreInjectionDescriptorViews(t *testing.T) {
	library := `<packaging>pom</packaging><profiles><profile><id>descriptor-target</id><activation><property><name>os.detected.name</name><value>linux</value></property></activation>` + fixtureDependencies(fixtureDependency("activated", "1", "")) + `</profile></profiles>`
	body := osExtensionFixture + fixtureManagement(fixtureDependency("library", "1", `<type>pom</type><scope>import</scope>`)) + fixtureDependencies(fixtureDependency("library", "1", ""))
	result, _ := resolveOSFixture(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, map[string]string{"library:1": library, "activated:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}})
	if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "activated"), []string{"1"}) {
		t.Fatalf("pre-injection BOM cache hid descriptor-system activation: %+v", result.AllDiagnostics())
	}
}
