package maven

import (
	"context"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func TestRepositoryLayoutsPreserveKnownCandidatesAndCoverage(t *testing.T) {
	for _, test := range []struct {
		name, requirement, selected string
		mirrors                     []mavenrepo.Mirror
		fallback, partial           bool
		calls                       int
	}{
		{name: "unsupported pin", requirement: "1", selected: "1", partial: true},
		{name: "mirror converts layout", requirement: "1", selected: "1", mirrors: []mavenrepo.Mirror{{ID: "mirror", URL: "https://mirror.invalid", Layout: mavenrepo.LayoutDefault, MirrorOf: "*"}}, calls: 2},
		{name: "descriptor fallback", requirement: "1", selected: "1", fallback: true, calls: 2},
		{name: "range keeps candidate and gap", requirement: "[1,3)", selected: "2", fallback: true, partial: true, calls: 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			settings := mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "legacy", URL: "https://legacy.invalid", Layout: "legacy"}}, Mirrors: test.mirrors}
			if test.fallback {
				settings.Repositories = append(settings.Repositories, mavenrepo.Repository{ID: "default", URL: "https://default.invalid"})
			}
			models := remoteModels(map[string]string{"library:1": fixtureDependencies(fixtureDependency("leaf", "2", "")), "library:2": fixtureDependencies(fixtureDependency("leaf", "2", "")), "leaf:2": ""})
			models["fixture/library/maven-metadata.xml"] = `<metadata><groupId>fixture</groupId><artifactId>library</artifactId><versioning><versions><version>1</version><version>2</version></versions></versioning></metadata>`
			result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": {Data: []byte(fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", test.requirement, ""))))}}, ResolveOptions{Environment: inventory.MavenEnvironment{JDK: "17"}, Repository: Repository{Settings: settings, Fetch: func(_ context.Context, route mavenrepo.Route, resource string) (io.ReadCloser, error) {
				calls++
				if route.Repository.ValidateLayout() != nil {
					t.Fatal("wrong path reached caller transport")
				}
				body, ok := models[resource]
				if !ok {
					t.Fatalf("unexpected resource %q", resource)
				}
				return io.NopCloser(strings.NewReader(body)), nil
			}}})
			if err != nil {
				t.Fatal(err)
			}
			if (result.Status == inventory.StatusPartial) != test.partial || !reflect.DeepEqual(resolvedVersions(result.Document, "library"), []string{test.selected}) || calls != test.calls {
				t.Fatalf("status=%s versions=%v calls=%d diagnostics=%+v", result.Status, resolvedVersions(result.Document, "library"), calls, result.Document.Diagnostics)
			}
			if test.partial != hasMetadataGap(result, inventory.MetadataLayout) {
				t.Fatal("layout coverage cause was lost or invented")
			}
			if test.calls > 0 && !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"2"}) {
				t.Fatal("supported fallback lost transitive candidate")
			}
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var restored inventory.Result
			if err = json.Unmarshal(data, &restored); err != nil {
				t.Fatal(err)
			}
			if err = inventory.ValidateReferences(restored.Document); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(restored.Document.Resolution, result.Document.Resolution) || restored.Document.Resolution.Maven.Repositories[0].Layout != "legacy" {
				t.Fatal("save/read lost layout context")
			}
			if _, err = restored.ForScope(inventory.Scope{DirectOnly: true}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestProjectRepositoryLayoutUsesActivatedProperties(t *testing.T) {
	for _, test := range []struct {
		name, profile, layout string
		calls                 int
	}{
		{"inactive", "", "", 1}, {"active default", "selected", mavenrepo.LayoutDefault, 1}, {"active legacy", "selected", "legacy", 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixtureProject("app", "1", `<properties><repo.layout>`+test.layout+`</repo.layout></properties><profiles><profile><id>selected</id><repositories><repository><id>project</id><url>https://project.invalid</url><layout>${repo.layout}</layout></repository></repositories></profile></profiles>`+fixtureDependencies(fixtureDependency("library", "1", "")))
			environment := inventory.MavenEnvironment{JDK: "17"}
			settings := mavenrepo.Settings{}
			if test.profile == "" {
				settings.Repositories = []mavenrepo.Repository{{ID: "default", URL: "https://default.invalid"}}
			} else {
				environment.Profiles = []string{test.profile}
			}
			calls := 0
			result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": {Data: []byte(root)}}, ResolveOptions{Environment: environment, AllowProjectRepositories: true, Repository: Repository{Settings: settings, Fetch: func(_ context.Context, route mavenrepo.Route, _ string) (io.ReadCloser, error) {
				calls++
				if route.Repository.ValidateLayout() != nil {
					t.Fatal("unresolved or unsupported layout reached transport")
				}
				return io.NopCloser(strings.NewReader(fixtureProject("library", "1", ""))), nil
			}}})
			if err != nil || calls != test.calls {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
			if hasMetadataGap(result, inventory.MetadataLayout) != (test.layout == "legacy") {
				t.Fatalf("activation/layout gap changed: %+v", result.Document.Diagnostics)
			}
			if test.calls > 0 && result.Status != inventory.StatusComplete {
				t.Fatalf("supported or inactive layout made result partial: %+v", result.Document.Diagnostics)
			}
		})
	}
}
