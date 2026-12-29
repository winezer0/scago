package maven

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func TestDependencyDiscoveryRetainsDeclaringSource(t *testing.T) {
	const project = `<project><modelVersion>4.0.0</modelVersion><groupId>source</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>source</groupId><artifactId>library</artifactId><version>2</version></dependency></dependencies></project>`
	const descriptor = `<project><modelVersion>4.0.0</modelVersion><groupId>source</groupId><artifactId>library</artifactId><version>2</version></project>`
	for _, available := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing descriptor", true: "available descriptor"}[available], func(t *testing.T) {
			origin := inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: AnalyzerID, RunID: "source-run"}
			options := ResolveOptions{Options: Options{Origin: origin}, Repository: Repository{Offline: true}}
			if available {
				options.Repository.Local = func(context.Context, Artifact) ([]byte, error) { return []byte(descriptor), nil }
			}
			result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": {Data: []byte(project)}}, options)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Document.Components) != 1 {
				t.Fatal("dependency identity lost")
			}
			component := result.Document.Components[0]
			located := false
			for _, ref := range component.Evidence {
				if ref.Location == nil || ref.Location.Path == "" {
					t.Fatalf("unlocated discovery reference replaced a known declaration: %+v", ref)
				}
				located = located || ref.Location.Path == "pom.xml"
			}
			if !located {
				t.Fatal("declaring POM was not retained as dependency evidence")
			}
			merged := inventory.Merge(inventory.Results{AnalyzerID: result})
			if len(merged.Components[0].Evidence) != len(component.Evidence) {
				t.Fatal("merge added a redundant source")
			}
			if _, err := inventory.Marshal(merged); err != nil {
				t.Fatal(err)
			}
		})
	}
}
