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
)

func TestSettingsProfilesPreserveConditionalVersions(t *testing.T) {
	settings, err := mavenrepo.ReadSettings([]byte(`<settings><profiles>
<profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><properties><selected>1</selected></properties></profile>
<profile><id>windows</id><activation><os><family>windows</family></os></activation><properties><selected>2</selected></properties></profile>
</profiles></settings>`), mavenrepo.SettingsReadOptions{Path: "task/settings.xml", Layer: mavenrepo.SettingsUser})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, os string
		versions []string
	}{
		{"unknown", "", []string{"1", "2"}}, {"linux", "Linux", []string{"1"}}, {"windows", "Windows 11", []string{"2"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "${selected}", ""))))}}, ResolveOptions{
				Settings: &settings, Environment: inventory.MavenEnvironment{OS: inventory.MavenOS{Name: test.os}},
				Repository: Repository{Offline: true, Local: func(_ context.Context, artifact Artifact) ([]byte, error) {
					return []byte(fixtureProject(artifact.Name, artifact.Version, "")), nil
				}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "library"), test.versions) {
				t.Fatalf("status=%s versions=%v diagnostics=%+v", result.Status, resolvedVersions(result.Document, "library"), result.Document.Diagnostics)
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var restored inventory.Result
			if err = json.Unmarshal(encoded, &restored); err != nil {
				t.Fatal(err)
			}
			if err = inventory.ValidateReferences(restored.Document); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(encoded), "task/settings.xml") {
				t.Fatal("settings property evidence lost")
			}
		})
	}
}

func TestSettingsRepositoriesBindActivatedCredentials(t *testing.T) {
	settings, err := mavenrepo.ReadSettings([]byte(`<settings><servers>
<server><id>private</id><username>user</username><password>task-secret</password></server>
<server><id>inactive</id><username>other</username><password>unused-secret</password></server>
</servers><activeProfiles><activeProfile>private</activeProfile></activeProfiles><profiles>
<profile><id>private</id><repositories><repository><id>private</id><url>${repo.url}</url></repository></repositories></profile>
<profile><id>inactive</id><repositories><repository><id>inactive</id><url>https://inactive.invalid</url></repository></repositories></profile>
</profiles></settings>`), mavenrepo.SettingsReadOptions{Path: "settings.xml", Layer: mavenrepo.SettingsUser})
	if err != nil {
		t.Fatal(err)
	}
	root := fixtureProject("app", "1", `<repositories><repository><id>private</id><url>https://untrusted.invalid</url></repository></repositories>`+fixtureDependencies(fixtureDependency("library", "1", "")))
	calls := 0
	result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(root)}}, ResolveOptions{
		Settings: &settings, AllowProjectRepositories: true, Environment: inventory.MavenEnvironment{Properties: map[string]string{"repo.url": "https://private.invalid/repository"}},
		Repository: Repository{Fetch: func(_ context.Context, route mavenrepo.Route, resource string) (io.ReadCloser, error) {
			calls++
			if route.Repository.URL != "https://private.invalid/repository" || route.Username != "user" || route.Password != "task-secret" {
				t.Fatalf("unexpected credential route id=%s url=%s", route.Repository.ID, route.Repository.URL)
			}
			return io.NopCloser(strings.NewReader(fixtureProject("library", "1", ""))), nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusComplete || calls != 1 {
		t.Fatalf("status=%s calls=%d diagnostics=%+v", result.Status, calls, result.Document.Diagnostics)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "task-secret") || strings.Contains(string(encoded), "unused-secret") {
		t.Fatal("credentials published")
	}
}

func TestRepositoryInterpolationUsesInheritedAndUserProperties(t *testing.T) {
	root := `<project><modelVersion>4.0.0</modelVersion><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath>parent.xml</relativePath></parent><artifactId>app</artifactId>
<repositories><repository><id>private</id><url>${repository.url}</url></repository></repositories>` + fixtureDependencies(fixtureDependency("library", "1", "")) + `</project>`
	for _, test := range []struct {
		name       string
		properties map[string]string
		want       string
	}{
		{"inherited", nil, "https://parent.invalid/repo"}, {"user", map[string]string{"repository.url": "https://user.invalid/repo"}, "https://user.invalid/repo"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := Resolve(context.Background(), fstest.MapFS{
				"pom.xml": &fstest.MapFile{Data: []byte(root)}, "parent.xml": &fstest.MapFile{Data: []byte(fixtureProject("parent", "1", `<properties><repository.url>https://parent.invalid/repo</repository.url></properties>`))},
			}, ResolveOptions{AllowProjectRepositories: true, Environment: inventory.MavenEnvironment{Properties: test.properties}, Repository: Repository{Fetch: func(_ context.Context, route mavenrepo.Route, _ string) (io.ReadCloser, error) {
				if route.Repository.URL != test.want {
					t.Fatalf("url=%s want=%s", route.Repository.URL, test.want)
				}
				return io.NopCloser(strings.NewReader(fixtureProject("library", "1", ""))), nil
			}}})
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != inventory.StatusComplete {
				t.Fatalf("diagnostics=%+v", result.Document.Diagnostics)
			}
		})
	}
}

func TestDisabledProjectRepositoryDoesNotCreateConditions(t *testing.T) {
	root := fixtureProject("app", "1", `<profiles><profile><id>untrusted</id><activation><os><family>windows</family></os></activation><repositories><repository><id>repo</id><url>${missing}</url></repository></repositories></profile></profiles>`)
	result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(root)}}, ResolveOptions{Repository: Repository{Offline: true}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 1 {
		t.Fatalf("status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.Document.Diagnostics)
	}
}

func TestLocalRepositoryResolvesOfflineRange(t *testing.T) {
	local := &mavenrepo.LocalRepository{FS: fstest.MapFS{
		"fixture/library/1/library-1.pom": &fstest.MapFile{Data: []byte(fixtureProject("library", "1", ""))},
		"fixture/library/2/library-2.pom": &fstest.MapFile{Data: []byte(fixtureProject("library", "2", fixtureDependencies(fixtureDependency("leaf", "3", ""))))},
		"fixture/leaf/3/leaf-3.pom":       &fstest.MapFile{Data: []byte(fixtureProject("leaf", "3", ""))},
	}}
	result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "[1,3)", ""))))}}, ResolveOptions{Repository: Repository{LocalRepository: local, Offline: true, Fetch: func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
		t.Fatal("offline made a network request")
		return nil, fs.ErrPermission
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "library"), []string{"2"}) || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"3"}) {
		t.Fatalf("status=%s components=%+v diagnostics=%+v", result.Status, result.Document.Components, result.Document.Diagnostics)
	}
}
