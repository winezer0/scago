package maven

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestExplicitTargetFactsDriveReviewedOSDictionary(t *testing.T) {
	version := "22.04"
	release := &inventory.MavenLinuxRelease{ID: "ubuntu", VersionID: &version, IDLike: []string{"debian"}}
	for _, test := range []struct {
		name        string
		bitness     int
		release     *inventory.MavenLinuxRelease
		field, want string
		partial     bool
	}{
		{"JVM overrides architecture", 32, nil, osDetectedBitness, "32", false},
		{"JVM unknown stays unknown", 0, nil, osDetectedBitness, "", true},
		{"release ID", 64, release, osDetectedRelease, "ubuntu", false},
		{"release version", 64, release, osDetectedReleaseVersion, "22.04", false},
		{"like ID", 64, release, osDetectedReleaseLikePrefix + "ubuntu", "true", false},
		{"like family", 64, release, osDetectedReleaseLikePrefix + "debian", "true", false},
		{"first requested like", 64, release, osDetectedClassifier, "linux-x86_64-debian", false},
		{"unknown release", 64, nil, osDetectedClassifier, "", true},
		{"absent release", 64, &inventory.MavenLinuxRelease{}, osDetectedClassifier, "linux-x86_64", false},
		{"unknown likeness before ID", 64, &inventory.MavenLinuxRelease{ID: "ubuntu"}, osDetectedClassifier, "", true},
		{"known no requested likeness", 64, &inventory.MavenLinuxRelease{ID: "ubuntu", IDLike: []string{}}, osDetectedClassifier, "linux-x86_64", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := `<properties><os.detection.classifierWithLikes>rhel,debian</os.detection.classifierWithLikes></properties>` + osExtensionFixture + fixtureDependencies(fixtureDependency("native", "1", `<classifier>${`+test.field+`}</classifier>`))
			environment := inventory.MavenEnvironment{JVMBitness: test.bitness, LinuxRelease: test.release, OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}}
			result, _ := resolveOSFixture(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, map[string]string{"native:1": ""}, environment)
			partial := result.Status == inventory.StatusPartial
			if partial != test.partial || len(result.Document.Components) != 1 {
				t.Fatalf("status=%s components=%+v diagnostics=%+v", result.Status, result.Document.Components, result.AllDiagnostics())
			}
			component := result.Document.Components[0]
			if !test.partial && !strings.Contains(component.PURL, "classifier="+test.want) {
				t.Fatalf("classifier=%s want=%s", component.PURL, test.want)
			}
			if test.partial && inventory.IdentityComplete(component) {
				t.Fatal("unknown facts became a matchable identity")
			}
		})
	}
}

func TestTargetReleaseActivationAndSourcePhaseBoundary(t *testing.T) {
	version := ""
	for _, test := range []struct {
		name    string
		release *inventory.MavenLinuxRelease
		graphs  int
		want    [][]string
	}{
		{"unknown", nil, 2, [][]string{{"pkg:maven/fixture/library@1"}, {"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf@1"}}},
		{"absent", &inventory.MavenLinuxRelease{}, 1, [][]string{{"pkg:maven/fixture/library@1"}}},
		{"known like", &inventory.MavenLinuxRelease{ID: "ubuntu", VersionID: &version, IDLike: []string{"debian"}}, 1, [][]string{{"pkg:maven/fixture/library@1", "pkg:maven/fixture/leaf@1"}}},
		{"known not like", &inventory.MavenLinuxRelease{ID: "alpine", IDLike: []string{}}, 1, [][]string{{"pkg:maven/fixture/library@1"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			profile := `<profiles>` + propertyProfile(osDetectedReleaseLikePrefix+"debian", "true", fixtureDependencies(fixtureDependency("leaf", "1", ""))) + `</profiles>`
			root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
			result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": profile, "leaf:1": ""}, inventory.MavenEnvironment{JVMBitness: 64, LinuxRelease: test.release, OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != test.graphs {
				t.Fatalf("coverage=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
			}
			assertScenarioPackages(t, result, test.want)
		})
	}
	root := fixtureProject("app", "1", osExtensionFixture+`<profiles>`+propertyProfile(osDetectedBitness, "64", fixtureDependencies(fixtureDependency("must-not-activate", "1", "")))+`</profiles>`)
	result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, nil, inventory.MavenEnvironment{JVMBitness: 64, OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}})
	if result.Status != inventory.StatusComplete || len(result.Document.Components) != 0 {
		t.Fatal("late facts reactivated source profile")
	}
}

func TestTargetFactsFingerprintAndSavedContext(t *testing.T) {
	first, err := prepareResolution(ResolveOptions{Environment: inventory.MavenEnvironment{JVMBitness: 32, LinuxRelease: &inventory.MavenLinuxRelease{ID: "ubuntu", IDLike: []string{}}}})
	if err != nil {
		t.Fatal(err)
	}
	changed := first
	changed.Environment.JVMBitness = 64
	second, err := prepareResolution(changed)
	if err != nil {
		t.Fatal(err)
	}
	if first.resolutionContext.Fingerprint == second.resolutionContext.Fingerprint {
		t.Fatal("bitness missing from fingerprint")
	}
	for _, release := range []*inventory.MavenLinuxRelease{
		{ID: "alpine", IDLike: []string{}},
		{ID: "ubuntu", VersionAbsent: true, IDLike: []string{}},
		{ID: "ubuntu", IDLike: nil},
	} {
		changed := first
		changed.Environment = first.Environment.Clone()
		changed.Environment.LinuxRelease = release
		other, err := prepareResolution(changed)
		if err != nil || first.resolutionContext.Fingerprint == other.resolutionContext.Fingerprint {
			t.Fatalf("release facts missing from fingerprint: %+v %v", release, err)
		}
	}
	data, err := json.Marshal(first.resolutionContext)
	if err != nil {
		t.Fatal(err)
	}
	var read inventory.ResolutionContext
	if err := json.Unmarshal(data, &read); err != nil || !reflect.DeepEqual(read.Maven.Environment, first.resolutionContext.Maven.Environment) {
		t.Fatalf("saved target lost: %s %v", data, err)
	}
	first.Environment.LinuxRelease.IDLike = append(first.Environment.LinuxRelease.IDLike, "other")
	if len(read.Maven.Environment.LinuxRelease.IDLike) != 0 {
		t.Fatal("stored facts share state")
	}
}

func TestReleaseVersionUnknownAbsentAndPresentEmpty(t *testing.T) {
	empty := ""
	for _, test := range []struct {
		name     string
		release  *inventory.MavenLinuxRelease
		graphs   int
		selected bool
	}{
		{"unknown", &inventory.MavenLinuxRelease{ID: "ubuntu"}, 2, true},
		{"absent", &inventory.MavenLinuxRelease{ID: "ubuntu", VersionAbsent: true}, 1, false},
		{"present empty", &inventory.MavenLinuxRelease{ID: "ubuntu", VersionID: &empty}, 1, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			profile := `<profiles>` + propertyProfile(osDetectedReleaseVersion, "", fixtureDependencies(fixtureDependency("leaf", "1", ""))) + `</profiles>`
			root := fixtureProject("app", "1", osExtensionFixture+fixtureDependencies(fixtureDependency("library", "1", "")))
			result, _ := resolveOSFixture(t, map[string]string{"pom.xml": root}, map[string]string{"library:1": profile, "leaf:1": ""}, inventory.MavenEnvironment{OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}, LinuxRelease: test.release})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != test.graphs || (len(resolvedVersions(result.Document, "leaf")) > 0) != test.selected {
				t.Fatalf("version presence was guessed: %+v", result)
			}
		})
	}
}
