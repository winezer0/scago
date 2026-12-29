package maven

import (
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
	"strings"
	"testing"
)

const wrapperFixtureURL = "https://repo.maven.apache.org/maven2/org/apache/maven/wrapper/maven-wrapper/3.2.0/maven-wrapper-3.2.0.jar"

func TestWrapperIdentityScopeAndStandardRoundtrip(t *testing.T) {
	for _, test := range []struct {
		name, content string
		want          []string
		partial       bool
	}{
		{"jar", "wrapperUrl=" + wrapperFixtureURL, []string{"maven-wrapper@3.2.0"}, false},
		{"Java escapes", "wrapper\\u0055rl=https\\://repo.maven.apache.org/maven2/org/apache/maven/wrapper/\\\n maven-wrapper/3.2.0/maven-wrapper-3.2.0.jar", []string{"maven-wrapper@3.2.0"}, false},
		{"distribution version", "wrapperVersion=3.3.2\ndistributionType=only-script", []string{"maven-wrapper-distribution@3.3.2"}, false},
		{"both artifacts", "wrapperVersion=3.3.2\nwrapperUrl=" + wrapperFixtureURL, []string{"maven-wrapper@3.2.0", "maven-wrapper-distribution@3.3.2"}, false},
		{"last declaration wins", "wrapperUrl=invalid\nwrapperUrl=" + wrapperFixtureURL, []string{"maven-wrapper@3.2.0"}, false},
		{"unknown wrapper", "distributionUrl=https://example.test/apache-maven-3.9.9-bin.zip", nil, true},
		{"unexpanded properties", "wrapperUrl=https://example.test/${env.WRAPPER}", nil, true},
		{"invalid unicode", "wrapperUrl=\\uQQQQ", nil, true},
		{"mismatched filename", "wrapperUrl=" + strings.Replace(wrapperFixtureURL, "-3.2.0.jar", "-3.3.2.jar", 1), nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := map[string]string{"pom.xml": fixtureProject("app", "1", fixtureDependencies(fixtureDependency("leaf", "1", ""))), ".mvn/" + wrapperManifest: test.content}
			result := resolveComplex(t, files, remoteModels(map[string]string{"leaf:1": ""}), inventory.MavenEnvironment{JDK: "17"})
			if (result.Status == inventory.StatusPartial) != test.partial {
				t.Fatalf("status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
			}
			names := map[string]bool{}
			for _, node := range result.Document.Nodes {
				if node.Purpose != inventory.PurposeBuildTool {
					continue
				}
				if len(node.Evidence) != 1 || node.Evidence[0].Location.Path != ".mvn/"+wrapperManifest || node.Evidence[0].Location.Snapshot == "" {
					t.Fatalf("tool evidence=%+v", node)
				}
				for _, component := range result.Document.Components {
					if component.ID == node.ComponentID {
						names[component.Name+"@"+component.Version] = true
					}
				}
			}
			if len(names) == 0 {
				t.Fatal("wrapper declaration disappeared")
			}
			for _, name := range test.want {
				if !names[name] {
					t.Fatalf("tools=%v want=%v", names, test.want)
				}
			}
			full := inventory.ForMatching(result.Document)
			if len(full.Components) != 1+len(test.want) {
				t.Fatalf("matching candidates=%+v", full.Components)
			}
			for _, scope := range []inventory.Scope{{ExcludeDev: true}, {DirectOnly: true}} {
				view, err := result.ForScope(scope)
				if err != nil || len(inventory.ForMatching(view.Document).Components) != len(full.Components) {
					t.Fatalf("unrelated scope removed tool: %+v %v", scope, err)
				}
			}
			view, err := result.ForScope(inventory.Scope{ExcludeTools: true})
			if err != nil || view.Status != inventory.StatusComplete || len(view.Document.Components) != 1 || view.Document.Components[0].Name != "leaf" {
				t.Fatalf("tool exclusion lost coverage/ordinary dependency: %+v %v", view, err)
			}
			data, err := sbom.MarshalCycloneDXResult(result)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := sbom.Parse(data, sbom.FormatCycloneDXJSON, "", 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(inventory.ForMatching(parsed.Document).Components) != len(full.Components) {
				t.Fatal("standard export lost matchable tool")
			}
			imported, err := (inventory.Result{Document: parsed.Document}).ForScope(inventory.Scope{ExcludeTools: true})
			if err != nil || len(inventory.ForMatching(imported.Document).Components) != 1 {
				t.Fatalf("standard import lost tool purpose: %+v %v", imported, err)
			}
		})
	}
}

func TestWrapperNearestInvocationBoundary(t *testing.T) {
	for _, local := range []bool{false, true} {
		files := map[string]string{"child/pom.xml": fixtureProject("child", "1", ""), ".mvn/" + wrapperManifest: "wrapperUrl=" + wrapperFixtureURL}
		if local {
			files["child/.mvn/marker"] = ""
		}
		options := ResolveOptions{}
		options.Path = "child/pom.xml"
		result := resolveComplexOptions(t, files, nil, options)
		want := 1
		if local {
			want = 0
		}
		if result.Status != inventory.StatusComplete || len(result.Document.Components) != want {
			t.Fatalf("nearest boundary wrong: local=%v status=%s components=%+v", local, result.Status, result.Document.Components)
		}
	}
}
