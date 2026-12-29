package maven

import (
	"context"
	"encoding/json"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func TestConditionalAnalysisRepeatableAndIsolated(t *testing.T) {
	const profiles = `<properties><chosen>1</chosen></properties><profiles><profile><id>default</id><activation><activeByDefault>true</activeByDefault></activation><properties><chosen>3</chosen></properties></profile><profile><id>ci</id><activation><property><name>env.CI</name></property></activation><properties><chosen>2</chosen></properties></profile></profiles>`
	parent := fixtureProject("parent", "1", profiles+fixtureManagement(fixtureDependency("leaf", "${chosen}", ""))+`<packaging>pom</packaging><modules><module>a</module><module>b</module></modules>`)
	child := `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>`
	files := fstest.MapFS{
		"pom.xml":   &fstest.MapFile{Data: []byte(parent)},
		"a/pom.xml": &fstest.MapFile{Data: []byte(child + "a</artifactId>" + fixtureDependencies(fixtureDependency("leaf", "", "")) + "</project>")},
		"b/pom.xml": &fstest.MapFile{Data: []byte(child + "b</artifactId><properties><chosen>4</chosen></properties>" + fixtureDependencies(fixtureDependency("leaf", "", "")) + "</project>")},
	}
	var baseline []byte
	for iteration := 0; iteration < 8; iteration++ {
		properties := map[string]string{}
		graphs := 6
		if iteration == 6 {
			properties["env.CI"] = "true"
			graphs = 3
		}
		reads := map[string]int{}
		result, err := Resolve(context.Background(), files, ResolveOptions{
			Environment: inventory.MavenEnvironment{Properties: properties},
			Repository: Repository{Offline: true, Local: func(_ context.Context, a Artifact) ([]byte, error) {
				reads[a.gav()]++
				if a.Name != "leaf" {
					return nil, fs.ErrNotExist
				}
				return []byte(fixtureProject(a.Name, a.Version, "")), nil
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != graphs {
			t.Fatalf("iteration=%d status=%s graphs=%d diagnostics=%+v", iteration, result.Status, len(result.Document.Graphs), result.AllDiagnostics())
		}
		for gav, count := range reads {
			if count != 1 {
				t.Fatalf("raw source refetched within scan: %s=%d", gav, count)
			}
		}
		identities := map[string]inventory.Component{}
		for _, c := range result.Document.Components {
			identities[c.ID] = c
		}
		for _, node := range result.Document.Nodes {
			if node.Project {
				continue
			}
			c := identities[node.ComponentID]
			switch node.Context[contextModule] {
			case "a/pom.xml":
				want := "2"
				if iteration != 6 && strings.Contains(node.Context[contextScenario], `!(target=["property-presence","","env.CI",""])`) {
					want = "3"
				}
				if c.Name != "leaf" || c.Version != want {
					t.Fatalf("a lost inherited conditional version: %+v %+v", node, c)
				}
			case "b/pom.xml":
				if c.Name != "leaf" || c.Version != "4" {
					t.Fatalf("b borrowed a's properties: %+v %+v", node, c)
				}
			default:
				t.Fatalf("unexpected consumer: %+v", node)
			}
		}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var read inventory.Result
		if err := json.Unmarshal(data, &read); err != nil {
			t.Fatal(err)
		}
		if iteration == 0 {
			baseline = data
		}
		if iteration != 6 && !reflect.DeepEqual(data, baseline) {
			t.Fatalf("identical analysis changed at iteration %d", iteration)
		}
		// Publishing owns its data; neither result mutation nor the next scan may
		// poison source snapshots or condition choices of another invocation.
		result.Document.Components[0].Version = "modified"
		wantProperties := map[string]string{}
		if iteration == 6 {
			wantProperties["env.CI"] = "true"
		}
		if !reflect.DeepEqual(properties, wantProperties) {
			t.Fatal("caller properties mutated")
		}
	}
}
