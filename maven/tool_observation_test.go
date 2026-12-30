package maven

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func TestObserveToolsReusesSourceEvidenceAndNativeGraphs(t *testing.T) {
	origin := inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: "native"}
	component := inventory.Component{PURL: "pkg:maven/g/project@1"}
	component.ID = inventory.ComponentID(component, origin)
	graph := inventory.Graph{Origin: origin, Entry: "pom.xml", Module: "pom.xml", OriginalRef: "native-root"}
	graph.ID = inventory.GraphID(graph)
	node := inventory.Occurrence(component, origin, "root", map[string]string{inventory.ContextEntry: "pom.xml", inventory.ContextModule: "pom.xml"})
	node.GraphID, node.Project = graph.ID, true
	for _, test := range []struct {
		name, content string
		partial       bool
	}{{"known", "wrapperVersion=3.3.2", false}, {"unknown", "distributionUrl=https://example.invalid/apache-maven-3.9.9-bin.zip", true}, {"absent", "", false}} {
		t.Run(test.name, func(t *testing.T) {
			document := inventory.Document{Origin: origin, Graphs: []inventory.Graph{graph}, ProjectComponents: []inventory.Component{component}, Nodes: []inventory.Node{node}}
			sources := fstest.MapFS{}
			if test.content != "" {
				sources[".mvn/wrapper/maven-wrapper.properties"] = &fstest.MapFile{Data: []byte(test.content)}
			}
			if err := ObserveTools(context.Background(), sources, &document, Options{Path: "pom.xml"}); err != nil {
				t.Fatal(err)
			}
			result, err := inventory.NewResult(document, inventory.Execution{Status: inventory.StatusComplete})
			if err != nil || (result.Status == inventory.StatusPartial) != test.partial {
				t.Fatalf("status=%s error=%v", result.Status, err)
			}
			if test.content == "" {
				if len(result.Document.Components) != 0 {
					t.Fatal("invented Wrapper")
				}
				return
			}
			if len(result.Document.Graphs) != 1 || len(result.Document.Components) != 1 || len(result.Document.Relations) != 1 {
				t.Fatal("Wrapper replaced native graph")
			}
			view, err := result.ForScope(inventory.Scope{ExcludeTools: true})
			if err != nil || len(view.Document.Components) != 0 {
				t.Fatalf("tool purpose=%v", err)
			}
		})
	}
}

func TestObserveToolsValidatesCallerOwnership(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ObserveTools(ctx, fstest.MapFS{}, &inventory.Document{}, Options{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := ObserveTools(context.Background(), nil, &inventory.Document{}, Options{}); err == nil {
		t.Fatal("nil source")
	}
	if err := ObserveTools(context.Background(), fstest.MapFS{}, nil, Options{}); err == nil {
		t.Fatal("nil document")
	}
	if err := ObserveTools(context.Background(), fstest.MapFS{}, &inventory.Document{}, Options{}); err == nil {
		t.Fatal("origin silently rebound")
	}
}
