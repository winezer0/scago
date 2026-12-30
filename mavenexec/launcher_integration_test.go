package mavenexec

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenrepo"
)

const launcherRootPOM = `<project><modelVersion>4.0.0</modelVersion><groupId>launcher</groupId><artifactId>root</artifactId><version>1</version><packaging>pom</packaging><properties><verified.argument>${scago.argument}</verified.argument></properties><modules><module>child</module></modules><dependencies><dependency><groupId>launcher</groupId><artifactId>configured</artifactId><version>${selected}</version></dependency></dependencies><profiles><profile><id>configured</id><modules><module>extra</module></modules></profile><profile><id>jvm</id><activation><property><name>scago.jvm.profile</name><value>yes</value></property></activation><dependencies><dependency><groupId>launcher</groupId><artifactId>jvm</artifactId><version>1</version></dependency></dependencies></profile><profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><dependencies><dependency><groupId>launcher</groupId><artifactId>default</artifactId><version>1</version></dependency></dependencies></profile></profiles></project>`

// TestStandardMavenProjectConfigurationIntegration is opt-in: the first run may
// fetch the pinned inspection plugins from Central into a private repository.
// The following cases replay that repository offline without host settings.
func TestStandardMavenProjectConfigurationIntegration(t *testing.T) {
	home, java := os.Getenv("SCAGO_MAVEN_LAUNCH_HOME"), os.Getenv("SCAGO_MAVEN_LAUNCH_JAVA")
	if home == "" || java == "" {
		t.Skip("explicit Maven/JDK launcher integration is not configured")
	}
	sources := fstest.MapFS{
		"pom.xml":           {Data: []byte(launcherRootPOM)},
		"child/pom.xml":     {Data: []byte(`<project><modelVersion>4.0.0</modelVersion><groupId>launcher</groupId><artifactId>child</artifactId><version>1</version></project>`)},
		"extra/pom.xml":     {Data: []byte(`<project><modelVersion>4.0.0</modelVersion><groupId>launcher</groupId><artifactId>extra</artifactId><version>1</version></project>`)},
		".mvn/maven.config": {Data: []byte("-Pconfigured\n-Dselected=2\n")},
		".mvn/jvm.config":   {Data: []byte("-Dscago.jvm.profile=yes\n")},
	}
	seed := fstest.MapFS{}
	for _, artifact := range []struct{ name, version string }{{"configured", "2"}, {"jvm", "1"}} {
		prefix := "launcher/" + artifact.name + "/" + artifact.version + "/" + artifact.name + "-" + artifact.version
		seed[prefix+".pom"] = &fstest.MapFile{Data: []byte(`<project><modelVersion>4.0.0</modelVersion><groupId>launcher</groupId><artifactId>` + artifact.name + `</artifactId><version>` + artifact.version + `</version></project>`)}
		seed[prefix+".jar"] = &fstest.MapFile{Data: []byte("PK\x05\x06" + strings.Repeat("\x00", 18))}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	capture := t.TempDir()
	runner := &oracleCommandRunner{directory: capture}
	var local fs.FS = seed
	offline := false
	if frozen := os.Getenv("SCAGO_MAVEN_LAUNCH_REPOSITORY"); frozen != "" {
		directory := t.TempDir()
		if err := os.CopyFS(directory, os.DirFS(frozen)); err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(directory, seed); err != nil {
			t.Fatal(err)
		}
		local, offline = os.DirFS(directory), true
	}
	options := Options{MavenHome: home, JavaExecutable: java, Runner: runner, Timeout: 3 * time.Minute,
		Resolve: maven.ResolveOptions{Workspace: true, AllowProjectRepositories: true, Options: maven.Options{Path: "."}, Repository: maven.Repository{Offline: offline, LocalRepository: &mavenrepo.LocalRepository{FS: local}}}}
	const complexValue = `space a"&echo SCAGO_INJECTION&"b 100%PATH% !value one\"two ends\`
	options.Resolve.Environment.Properties = map[string]string{"scago.argument": complexValue}
	result, err := Resolve(ctx, sources, options)
	if result.Status != inventory.StatusComplete {
		probe, readErr := os.ReadFile(filepath.Join(capture, "command-1.log"))
		t.Logf("synthetic runtime probe: %q read=%v", probe, readErr)
	}
	assertLauncherResult(t, result, err)
	assertEffectiveProperty(t, runner.workspace, complexValue)
	cache := filepath.Join(runner.workspace, cacheDirectory)
	options.Resolve.Repository.LocalRepository = &mavenrepo.LocalRepository{FS: os.DirFS(cache)}
	options.Resolve.Repository.Offline = true
	options.Runner = nil
	for _, test := range []string{"environment Maven and Java", "PATH Maven and Java", "explicit Java overrides environment", "paths with spaces", "task settings override project options"} {
		t.Run(test, func(t *testing.T) {
			current := options
			current.MavenHome, current.JavaExecutable = "", ""
			current.Environment = map[string]string{"MAVEN_HOME": home, "M2_HOME": "", "JAVA_HOME": filepath.Dir(filepath.Dir(java))}
			switch test {
			case "PATH Maven and Java":
				current.Environment["MAVEN_HOME"], current.Environment["JAVA_HOME"] = "", ""
				current.Environment["PATH"] = filepath.Join(home, "bin") + string(os.PathListSeparator) + filepath.Dir(java) + string(os.PathListSeparator) + os.Getenv("PATH")
			case "explicit Java overrides environment":
				current.JavaExecutable = java
				current.Environment["JAVA_HOME"] = filepath.Join(t.TempDir(), "missing-jdk")
			case "paths with spaces":
				spaced := filepath.Join(t.TempDir(), "temporary files")
				if err := os.MkdirAll(spaced, 0700); err != nil {
					t.Fatal(err)
				}
				current.MavenHome = filepath.Join(spaced, "Maven installation")
				if err := os.CopyFS(current.MavenHome, os.DirFS(home)); err != nil {
					t.Fatal(err)
				}
				for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
					t.Setenv(key, spaced)
				}
			case "task settings override project options":
				modified := sources[".mvn/maven.config"].Data
				sources[".mvn/maven.config"] = &fstest.MapFile{Data: append(slices.Clone(modified), []byte("-s\nmissing-settings.xml\n-gs\nmissing-global.xml\n-Dmaven.repo.local="+filepath.Join(t.TempDir(), "unowned")+"\n")...)}
				defer func() { sources[".mvn/maven.config"] = &fstest.MapFile{Data: modified} }()
			}
			observed, runErr := Resolve(ctx, sources, current)
			assertLauncherResult(t, observed, runErr)
		})
	}
	t.Run("shared runtime paths and conflict mediation", func(t *testing.T) {
		assertLauncherSharedPaths(t, ctx, options, cache)
	})
}

func assertEffectiveProperty(t *testing.T, directory, expected string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(directory, "*"+effectiveFileSuffix))
	if err != nil || len(files) != 1 {
		t.Fatalf("effective POM unavailable: %v %v", files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var model struct {
		Projects []struct {
			ArtifactID string `xml:"artifactId"`
			Value      string `xml:"properties>verified.argument"`
		} `xml:"project"`
	}
	if err = xml.Unmarshal(data, &model); err != nil || len(model.Projects) != 3 {
		t.Fatalf("effective POM decoding: %v", err)
	}
	for _, project := range model.Projects {
		if project.ArtifactID != "root" {
			continue
		}
		if project.Value != expected {
			t.Fatalf("Maven argument changed: %q", project.Value)
		}
		return
	}
	t.Fatal("root effective POM missing")
}

func assertLauncherResult(t *testing.T, result inventory.Result, err error) {
	t.Helper()
	if err != nil || result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 3 || len(result.Document.Components) != 2 {
		t.Fatalf("native project configuration: error=%v status=%s graphs=%d components=%d diagnostics=%+v", err, result.Status, len(result.Document.Graphs), len(result.Document.Components), result.AllDiagnostics())
	}
	for _, component := range result.Document.Components {
		if component.Name != "configured" && component.Name != "jvm" || component.Name == "configured" && component.Version != "2" {
			t.Fatalf("wrong profile/property result: %+v", component)
		}
	}
	if result.Document.Resolution.Policy != nativePolicy || result.Document.Resolution.Maven.Command.Executable == "" {
		t.Fatal("standard launcher context missing")
	}
	data, marshalErr := json.Marshal(result)
	var restored inventory.Result
	if marshalErr != nil || json.Unmarshal(data, &restored) != nil || restored.Validate() != nil {
		t.Fatalf("native result roundtrip: %v", marshalErr)
	}
}
