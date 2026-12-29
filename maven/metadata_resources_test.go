package maven

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func hasMetadataGap(result inventory.Result, code string) bool {
	for _, issue := range result.AllDiagnostics() {
		if issue.Code == code && issue.CoverageImpact == inventory.CoverageIncomplete {
			return true
		}
	}
	return false
}

func TestMetadataResourcesPreserveConfirmedComponents(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("left", "1", "")+fixtureDependency("right", "1", "")))
	models := remoteModels(map[string]string{"left:1": fixtureDependencies(fixtureDependency("leaf", "2", "")), "right:1": "", "leaf:2": ""})
	left := models[(Artifact{Group: "fixture", Name: "left", Version: "1"}).pomPath("1")]
	total := int64(len(root))
	for _, body := range models {
		total += int64(len(body))
	}
	for _, test := range []struct {
		name        string
		limits      inventory.MavenMetadataLimits
		status, gap string
	}{
		{"exact read and retention boundary", inventory.MavenMetadataLimits{MaxReadBytes: total, MaxRetainedBytes: total}, inventory.StatusComplete, ""},
		{"read truncation", inventory.MavenMetadataLimits{MaxReadBytes: int64(len(root) + len(left))}, inventory.StatusPartial, diagnosticMetadataReadLimit},
		{"retention truncation", inventory.MavenMetadataLimits{MaxRetainedBytes: int64(len(root) + len(left))}, inventory.StatusPartial, diagnosticMetadataRetentionLimit},
		{"fresh task after truncation", inventory.MavenMetadataLimits{}, inventory.StatusComplete, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := map[string]int{}
			options := ResolveOptions{MetadataLimits: test.limits, Environment: inventory.MavenEnvironment{JDK: "17"}, Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "explicit", URL: "https://repo.example.invalid"}}}, Fetch: func(_ context.Context, _ mavenrepo.Route, resource string) (io.ReadCloser, error) {
				calls[resource]++
				body, exists := models[resource]
				if !exists {
					return nil, fmt.Errorf("unexpected resource %s", resource)
				}
				return io.NopCloser(strings.NewReader(body)), nil
			}}}
			result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": {Data: []byte(root)}}, options)
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if result.Status != test.status || test.gap != "" && !hasMetadataGap(result, test.gap) {
				t.Fatalf("status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
			}
			for name, version := range map[string]string{"left": "1", "right": "1", "leaf": "2"} {
				if !reflect.DeepEqual(resolvedVersions(result.Document, name), []string{version}) {
					t.Fatalf("confirmed %s:%s disappeared", name, version)
				}
			}
			for _, issue := range result.AllDiagnostics() {
				if issue.Code == inventory.MetadataInvalid || issue.Code == inventory.MetadataNotFound {
					t.Fatalf("resource limit mislabeled: %+v", issue)
				}
			}
			if result.Document.Resolution.Maven.MetadataLimits != test.limits.Defaults() {
				t.Fatal("effective metadata limits were not persisted")
			}
			if test.status == inventory.StatusComplete {
				for resource, count := range calls {
					if count != 1 {
						t.Fatalf("accepted descriptor reread: %s %d", resource, count)
					}
				}
			}
		})
	}
}

func TestMetadataLimitBeforeEntryAdmissionIsExplicit(t *testing.T) {
	for _, limits := range []inventory.MavenMetadataLimits{{MaxReadBytes: 1}, {MaxRetainedBytes: 1}} {
		result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": {Data: []byte(fixtureProject("app", "1", ""))}}, ResolveOptions{MetadataLimits: limits})
		if err != nil || result.Status != inventory.StatusPartial || len(result.Document.Nodes) != 0 || len(result.AllDiagnostics()) == 0 {
			t.Fatalf("result=%+v err=%v", result, err)
		}
		if result.Document.Resolution == nil || result.Document.Resolution.Maven.MetadataLimits != limits.Defaults() {
			t.Fatal("entry admission failure lost its configuration")
		}
	}
}

func TestNativeCatalogAccountingAndCacheReuse(t *testing.T) {
	const metadata = `<metadata><groupId>fixture</groupId><artifactId>library</artifactId><versioning><versions><version>1</version><version>2</version></versions></versioning></metadata>`
	calls := 0
	options, err := prepareResolution(ResolveOptions{Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "explicit", URL: "https://repo.example.invalid"}}}, Fetch: func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
		calls++
		return io.NopCloser(strings.NewReader(metadata)), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	sources := newProjectSources(fstest.MapFS{}, options)
	defer sources.release()
	r := newResolution(context.Background(), sources, options)
	request := versionRequirement{artifact: Artifact{Group: "fixture", Name: "library"}, version: "[1,3)"}
	for range 2 {
		values, ok := r.versions(request)
		if !ok || !reflect.DeepEqual(values, []string{"1", "2"}) {
			t.Fatalf("values=%v available=%v", values, ok)
		}
	}
	if calls != 1 || sources.budget.metadata.read != int64(len(metadata)) || sources.budget.metadata.retained != int64(len(metadata)) {
		t.Fatalf("calls=%d read=%d retained=%d", calls, sources.budget.metadata.read, sources.budget.metadata.retained)
	}
}

func TestCallerCatalogAccountingAndCacheReuse(t *testing.T) {
	calls := 0
	options, err := prepareResolution(ResolveOptions{Versions: func(context.Context, string, string) ([]string, error) { calls++; return []string{"1", "22"}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	sources := newProjectSources(fstest.MapFS{}, options)
	defer sources.release()
	r := newResolution(context.Background(), sources, options)
	for range 2 {
		if _, ok := r.versions(versionRequirement{artifact: Artifact{Group: "fixture", Name: "library"}}); !ok {
			t.Fatal("caller catalog unavailable")
		}
	}
	if calls != 1 || sources.budget.metadata.read != 3 || sources.budget.metadata.retained != 3 {
		t.Fatal("caller catalog was not charged once by returned UTF-8 input size")
	}
}

func TestMetadataRetryCountsFailedBytesWithoutRetainingThem(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
	model := fixtureProject("library", "1", "")
	for _, includeFailedBytes := range []bool{false, true} {
		t.Run(fmt.Sprint(includeFailedBytes), func(t *testing.T) {
			calls := 0
			limit := int64(len(root) + len(model))
			if includeFailedBytes {
				limit += 3
			}
			options := ResolveOptions{MetadataLimits: inventory.MavenMetadataLimits{MaxReadBytes: limit, MaxRetainedBytes: int64(len(root) + len(model))}, Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "explicit", URL: "https://repo.example.invalid"}}}, Fetch: func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
				calls++
				if calls == 1 {
					return io.NopCloser(&failedMetadataReader{}), nil
				}
				return io.NopCloser(strings.NewReader(model)), nil
			}}}
			result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": {Data: []byte(root)}}, options)
			if err != nil {
				t.Fatal(err)
			}
			if calls != 2 || len(result.Document.Components) != 1 || result.Document.Components[0].Version != "1" {
				t.Fatalf("calls=%d result=%+v", calls, result)
			}
			if includeFailedBytes && result.Status != inventory.StatusComplete || !includeFailedBytes && !hasMetadataGap(result, diagnosticMetadataReadLimit) {
				t.Fatalf("failed bytes were not accounted: %s %+v", result.Status, result.AllDiagnostics())
			}
		})
	}
}

func TestWorkspaceMetadataLimitKeepsEarlierGraphsAndCachedDescriptors(t *testing.T) {
	first := fixtureProject("a", "1", fixtureDependencies(fixtureDependency("first", "1", "")))
	second := fixtureProject("b", "1", fixtureDependencies(fixtureDependency("second", "2", "")+fixtureDependency("first", "1", "")))
	accepted := fixtureProject("first", "1", "")
	options := ResolveOptions{Workspace: true, MetadataLimits: inventory.MavenMetadataLimits{MaxReadBytes: int64(len(first) + len(second) + len(accepted))}, Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "explicit", URL: "https://repo.example.invalid"}}}, Fetch: func(_ context.Context, _ mavenrepo.Route, resource string) (io.ReadCloser, error) {
		if strings.Contains(resource, "/first/") {
			return io.NopCloser(strings.NewReader(accepted)), nil
		}
		return io.NopCloser(strings.NewReader(fixtureProject("second", "2", ""))), nil
	}}}
	files := fstest.MapFS{"a/pom.xml": {Data: []byte(first)}, "b/pom.xml": {Data: []byte(second)}}
	result, err := Resolve(context.Background(), files, options)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusPartial || !hasMetadataGap(result, diagnosticMetadataReadLimit) || len(result.Document.Graphs) != 2 || len(result.Document.Relations) != 3 {
		t.Fatalf("earlier graphs lost: status=%s graphs=%d edges=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), len(result.Document.Relations), result.AllDiagnostics())
	}
	projects := result.Document.Analysis.Projects
	if len(projects) != 2 || projects[0].Status != inventory.StatusComplete || projects[1].Status != inventory.StatusPartial {
		t.Fatalf("per-entry state changed: %+v", projects)
	}
	if !reflect.DeepEqual(resolvedVersions(result.Document, "first"), []string{"1"}) || !reflect.DeepEqual(resolvedVersions(result.Document, "second"), []string{"2"}) {
		t.Fatal("known dependency versions disappeared")
	}
	if err := inventory.ValidateReferences(result.Document); err != nil {
		t.Fatal(err)
	}
}

func TestWorkspaceMetadataFailureCannotDeactivateSelectedModule(t *testing.T) {
	root := fixtureProject("app", "1", `<modules><module>z-child</module></modules>`)
	files := fstest.MapFS{"pom.xml": {Data: []byte(root)}, "z-child/pom.xml": {Data: []byte(fixtureProject("child", "1", ""))}}
	result, err := Resolve(context.Background(), files, ResolveOptions{Workspace: true, MetadataLimits: inventory.MavenMetadataLimits{MaxReadBytes: int64(len(root))}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusPartial || !hasMetadataGap(result, diagnosticMetadataReadLimit) {
		t.Fatalf("status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
	}
	input := workspaceInput(t, result, "z-child/pom.xml")
	if input.Role == inventory.InputUnselected || inputSelection(t, result, input.Path, "pom.xml").State != inventory.SelectionActive {
		t.Fatalf("resource failure deactivated selected module: %+v", input)
	}
}

func TestLocalCallbackAccountingAndAcceptedReuse(t *testing.T) {
	const resource = "local"
	data := fixtureProject("library", "1", "")
	calls := 0
	options, err := prepareResolution(ResolveOptions{Repository: Repository{Offline: true, Local: func(context.Context, Artifact) ([]byte, error) { calls++; return []byte(data), nil }}})
	if err != nil {
		t.Fatal(err)
	}
	sources := newProjectSources(fstest.MapFS{}, options)
	defer sources.release()
	r := newResolution(context.Background(), sources, options)
	repository := r.repository(nil)
	for range 2 {
		model, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: "1"})
		if err != nil || model.POM == nil {
			t.Fatalf("%s: model=%+v err=%v", resource, model, err)
		}
	}
	if calls != 1 || sources.budget.metadata.read != int64(len(data)) || sources.budget.metadata.retained != int64(len(data)) {
		t.Fatal("accepted local callback input charged more than once")
	}
}

func TestUnadmittedDescriptorCannotCommitProvisionalModel(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
	models := remoteModels(map[string]string{"library:1": fixtureDependencies(fixtureDependency("uncommitted", "9", "")), "uncommitted:9": ""})
	result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, ResolveOptions{MetadataLimits: inventory.MavenMetadataLimits{MaxRetainedBytes: int64(len(root))}})
	if !hasMetadataGap(result, diagnosticMetadataRetentionLimit) || !reflect.DeepEqual(resolvedVersions(result.Document, "library"), []string{"1"}) {
		t.Fatal("known request or resource reason lost")
	}
	if len(resolvedVersions(result.Document, "uncommitted")) != 0 {
		t.Fatal("validation callback committed a model after its raw descriptor admission failed")
	}
}

func TestMetadataLimitKeepsConditionalVersionsAndResetsBetweenTasks(t *testing.T) {
	root := fixtureProject("app", "1", `<properties><selected>1</selected></properties><profiles><profile><id>ci</id><activation><property><name>env.CI</name></property></activation><properties><selected>2</selected></properties></profile></profiles>`+fixtureDependencies(fixtureDependency("library", "${selected}", "")))
	models := remoteModels(map[string]string{"library:1": "", "library:2": ""})
	first := models[(Artifact{Group: "fixture", Name: "library", Version: "1"}).pomPath("1")]
	options := ResolveOptions{MetadataLimits: inventory.MavenMetadataLimits{MaxReadBytes: int64(len(root) + len(first))}}
	result := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, options)
	if result.Status != inventory.StatusPartial || len(result.Document.Graphs) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "library"), []string{"1", "2"}) || !hasMetadataGap(result, diagnosticMetadataReadLimit) {
		t.Fatalf("conditional versions lost: %s %v %+v", result.Status, resolvedVersions(result.Document, "library"), result.AllDiagnostics())
	}
	for _, component := range result.Document.Components {
		for _, declaration := range component.Declarations {
			if len(declaration.Conditions) == 0 {
				t.Fatal("truncated conditional version lost its hypothesis")
			}
		}
	}
	options.Environment.Properties = map[string]string{"env.CI": "1"}
	next := resolveComplexOptions(t, map[string]string{"pom.xml": root}, models, options)
	if next.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(next.Document, "library"), []string{"2"}) {
		t.Fatal("a new task inherited a previous task's exhausted input budget or inactive version")
	}
}
