package maven

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func resolveBounded(t *testing.T, files map[string]string, options ResolveOptions) inventory.Result {
	t.Helper()
	sources := fstest.MapFS{}
	for name, body := range files {
		sources[name] = &fstest.MapFile{Data: []byte(body)}
	}
	if options.Environment.JDK == "" {
		options.Environment.JDK = "17"
	}
	result, err := Resolve(context.Background(), sources, options)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var saved inventory.Result
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	return saved
}

func boundedRepository(models map[string]string) Repository {
	return Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "public", URL: "https://fixture.invalid"}}}, Fetch: func(_ context.Context, _ mavenrepo.Route, resource string) (io.ReadCloser, error) {
		if body, ok := models[resource]; ok {
			return io.NopCloser(strings.NewReader(body)), nil
		}
		return nil, inventory.MetadataHTTPError{Status: 404}
	}}
}

func requireBudgetGap(t *testing.T, result inventory.Result) {
	t.Helper()
	if result.Status != inventory.StatusPartial {
		t.Fatalf("budget-limited status=%s", result.Status)
	}
	for _, d := range result.AllDiagnostics() {
		if d.Code == diagnosticResolutionLimit && d.CoverageImpact == inventory.CoverageIncomplete {
			return
		}
	}
	t.Fatalf("budget reason missing: %+v", result.AllDiagnostics())
}

func TestResolveAggregateGraphBudget(t *testing.T) {
	files := map[string]string{"pom.xml": fixtureProject("root", "1", `<modules><module>a</module><module>b</module></modules>`), "a/pom.xml": fixtureProject("a", "1", fixtureDependencies(fixtureDependency("leaf", "1", ""))), "b/pom.xml": fixtureProject("b", "1", fixtureDependencies(fixtureDependency("leaf", "2", "")))}
	for _, test := range []struct {
		name   string
		limits inventory.Limits
	}{{"nodes", inventory.Limits{Nodes: 4}}, {"components", inventory.Limits{Components: 3}}, {"edges", inventory.Limits{Edges: 1}}} {
		t.Run(test.name, func(t *testing.T) {
			result := resolveBounded(t, files, ResolveOptions{Limits: test.limits, Repository: boundedRepository(remoteModels(map[string]string{"leaf:1": "", "leaf:2": ""}))})
			requireBudgetGap(t, result)
			if test.limits.Nodes > 0 && len(result.Document.Nodes) > test.limits.Nodes || test.limits.Components > 0 && len(result.Document.Components)+len(result.Document.ProjectComponents) > test.limits.Components || test.limits.Edges > 0 && len(result.Document.Relations) > test.limits.Edges {
				t.Fatalf("aggregate limit bypassed: nodes=%d components=%d edges=%d", len(result.Document.Nodes), len(result.Document.Components)+len(result.Document.ProjectComponents), len(result.Document.Relations))
			}
			if len(resolvedVersions(result.Document, "leaf")) == 0 {
				t.Fatal("previously resolved module facts lost")
			}
		})
	}
}

func TestResolveConditionalGraphsShareBudget(t *testing.T) {
	root := fixtureProject("app", "1", `<properties><selected>1</selected></properties><profiles><profile><id>linux</id><activation><os><name>Linux</name></os></activation><properties><selected>2</selected></properties></profile></profiles>`+fixtureDependencies(fixtureDependency("target", "${selected}", "")))
	result := resolveBounded(t, map[string]string{"pom.xml": root}, ResolveOptions{Limits: inventory.Limits{Nodes: 3}, Repository: boundedRepository(remoteModels(map[string]string{"target:1": "", "target:2": ""}))})
	requireBudgetGap(t, result)
	if len(result.Document.Nodes) > 3 || len(result.Document.Components) == 0 {
		t.Fatalf("conditional budget/facts: nodes=%d components=%d", len(result.Document.Nodes), len(result.Document.Components))
	}
	production, err := result.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil || production.Status != inventory.StatusPartial {
		t.Fatal("unattributed budget gap was hidden by scope projection")
	}
}

func TestModelBudgetCountsLoadingParentsAcrossRebuilds(t *testing.T) {
	root := `<project><parent><groupId>fixture</groupId><artifactId>parent1</artifactId><version>1</version><relativePath/></parent><artifactId>app</artifactId>` + fixtureDependencies(fixtureDependency("known", "1", "")) + `</project>`
	models := remoteModels(map[string]string{"parent1:1": `<parent><groupId>fixture</groupId><artifactId>parent2</artifactId><version>1</version><relativePath/></parent>`, "parent2:1": "", "known:1": ""})
	repository := boundedRepository(models)
	var reads int
	fetch := repository.Fetch
	repository.Fetch = func(ctx context.Context, route mavenrepo.Route, resource string) (io.ReadCloser, error) {
		reads++
		return fetch(ctx, route, resource)
	}
	result := resolveBounded(t, map[string]string{"pom.xml": root}, ResolveOptions{MaxModels: 2, Repository: repository})
	requireBudgetGap(t, result)
	if reads > 1 || len(resolvedVersions(result.Document, "known")) != 1 {
		t.Fatalf("model admissions/known facts: reads=%d known=%v", reads, resolvedVersions(result.Document, "known"))
	}
}

func TestModelDepthBoundsParentBOMAndModuleHierarchy(t *testing.T) {
	for _, kind := range []string{"parent", "BOM", "module"} {
		t.Run(kind, func(t *testing.T) {
			files := map[string]string{}
			models := map[string]string{"known:1": ""}
			for i := 1; i <= 5; i++ {
				next := fmt.Sprintf("model%d", i+1)
				body := ""
				if i < 5 && kind == "parent" {
					body = `<parent><groupId>fixture</groupId><artifactId>` + next + `</artifactId><version>1</version><relativePath/></parent>`
				}
				if i < 5 && kind == "BOM" {
					body = fixtureManagement(fixtureDependency(next, "1", `<type>pom</type><scope>import</scope>`))
				}
				models[fmt.Sprintf("model%d:1", i)] = body
			}
			root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("known", "1", "")))
			switch kind {
			case "parent":
				root = `<project><parent><groupId>fixture</groupId><artifactId>model1</artifactId><version>1</version><relativePath/></parent><artifactId>app</artifactId>` + fixtureDependencies(fixtureDependency("known", "1", "")) + `</project>`
			case "BOM":
				root = fixtureProject("app", "1", fixtureManagement(fixtureDependency("model1", "1", `<type>pom</type><scope>import</scope>`))+fixtureDependencies(fixtureDependency("known", "1", "")))
			case "module":
				root = fixtureProject("app", "1", `<modules><module>child</module></modules>`+fixtureDependencies(fixtureDependency("known", "1", "")))
				files["child/pom.xml"] = fixtureProject("child", "1", `<modules><module>nested</module></modules>`)
				files["child/nested/pom.xml"] = fixtureProject("nested", "1", "")
			}
			files["pom.xml"] = root
			repository := boundedRepository(remoteModels(models))
			var deepest bool
			fetch := repository.Fetch
			repository.Fetch = func(ctx context.Context, route mavenrepo.Route, resource string) (io.ReadCloser, error) {
				deepest = deepest || strings.Contains(resource, "model2/")
				return fetch(ctx, route, resource)
			}
			result := resolveBounded(t, files, ResolveOptions{Repository: repository, MaxModelDepth: 2})
			requireBudgetGap(t, result)
			if deepest || len(resolvedVersions(result.Document, "known")) != 1 || kind == "module" && len(result.Document.ProjectComponents) != 2 {
				t.Fatalf("depth not bounded/known facts lost: deepest=%v projects=%d", deepest, len(result.Document.ProjectComponents))
			}
		})
	}
}

func TestGraphBudgetReleasesMediationDrafts(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("target", "[1,3)", "")))
	result := resolveBounded(t, map[string]string{"pom.xml": root}, ResolveOptions{Limits: inventory.Limits{Nodes: 2, Components: 2, Edges: 1}, Versions: func(context.Context, string, string) ([]string, error) { return []string{"1", "2"}, nil }, Repository: boundedRepository(remoteModels(map[string]string{"target:2": ""}))})
	if result.Status != inventory.StatusComplete || len(result.Document.Nodes) != 2 || len(resolvedVersions(result.Document, "target")) != 1 || resolvedVersions(result.Document, "target")[0] != "2" {
		t.Fatalf("draft consumed retained budget: status=%s nodes=%d diagnostics=%+v", result.Status, len(result.Document.Nodes), result.AllDiagnostics())
	}
}

func TestSharedComponentConsumesOneIdentityBudget(t *testing.T) {
	files := map[string]string{"pom.xml": fixtureProject("root", "1", `<modules><module>a</module><module>b</module></modules>`), "a/pom.xml": fixtureProject("a", "1", fixtureDependencies(fixtureDependency("leaf", "1", ""))), "b/pom.xml": fixtureProject("b", "1", fixtureDependencies(fixtureDependency("leaf", "1", "")))}
	result := resolveBounded(t, files, ResolveOptions{Limits: inventory.Limits{Nodes: 5, Components: 4, Edges: 2}, Repository: boundedRepository(remoteModels(map[string]string{"leaf:1": ""}))})
	if result.Status != inventory.StatusComplete || len(result.Document.Nodes) != 5 || len(result.Document.Relations) != 2 {
		t.Fatalf("identity charged per occurrence: status=%s nodes=%d edges=%d", result.Status, len(result.Document.Nodes), len(result.Document.Relations))
	}
}

func TestGraphDepthTerminalModelDoesNotReportGap(t *testing.T) {
	for _, transitive := range []bool{false, true} {
		t.Run(fmt.Sprint(transitive), func(t *testing.T) {
			body := ""
			if transitive {
				body = fixtureDependencies(fixtureDependency("deeper", "1", ""))
			}
			root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("target", "1", "")))
			result := resolveBounded(t, map[string]string{"pom.xml": root}, ResolveOptions{MaxGraphDepth: 1, Repository: boundedRepository(remoteModels(map[string]string{"target:1": body}))})
			if transitive {
				requireBudgetGap(t, result)
			} else if result.Status != inventory.StatusComplete {
				t.Fatal("terminal descriptor falsely reported incomplete")
			}
		})
	}
}

func TestCachedReactorParentRecoversIrrelevantRelativeBudgetGap(t *testing.T) {
	files := map[string]string{
		"pom.xml":        fixtureProject("root", "1", `<modules><module>parent</module><module>child</module></modules>`),
		"parent/pom.xml": fixtureProject("parent", "1", ""),
		"child/pom.xml":  `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath>../unavailable.xml</relativePath></parent><artifactId>child</artifactId></project>`,
	}
	result := resolveBounded(t, files, ResolveOptions{MaxModels: 3})
	if result.Status != inventory.StatusComplete || len(result.Document.ProjectComponents) != 3 || len(result.AllDiagnostics()) != 0 {
		t.Fatalf("recovered parent falsely reported incomplete: status=%s projects=%d diagnostics=%+v", result.Status, len(result.Document.ProjectComponents), result.AllDiagnostics())
	}
}

func TestBudgetBlockedIdentityIsNotReportedAsInvalidMetadata(t *testing.T) {
	root := `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><artifactId>app</artifactId>` + fixtureDependencies(fixtureDependency("known", "1", "")) + `</project>`
	parent := `<project><parent><groupId>fixture</groupId><artifactId>grand</artifactId><version>1</version><relativePath/></parent><artifactId>parent</artifactId><version>${revision}</version></project>`
	models := remoteModels(map[string]string{"grand:1": `<properties><revision>1</revision></properties>`, "known:1": ""})
	models["fixture/parent/1/parent-1.pom"] = parent
	result := resolveBounded(t, map[string]string{"pom.xml": root}, ResolveOptions{Repository: boundedRepository(models), MaxModelDepth: 2})
	requireBudgetGap(t, result)
	for _, d := range result.AllDiagnostics() {
		if d.Code == inventory.MetadataInvalid {
			t.Fatal("a budget-blocked parent was blamed on repository metadata")
		}
	}
}
