package main

import (
	"github.com/winezer0/scago/inventory"
	"testing"
)

// Keep the original POM acceptance unchanged while independently asserting the
// newly audited tools and their entry/scenario occurrences from pinned sources.
func assertPublicToolScope(t *testing.T, result inventory.Result, name string, workspace bool) inventory.Result {
	t.Helper()
	expected := ""
	wantNodes := 0
	switch name {
	case "junit4":
		expected = "pkg:maven/io.takari/maven-wrapper@0.2.3"
		wantNodes = 1
	case "guava":
		expected = "pkg:maven/org.apache.maven.wrapper/maven-wrapper@3.2.0"
		wantNodes = 1
		if workspace {
			wantNodes = 5
		}
	case "jackson-databind":
		expected = "pkg:maven/org.apache.maven.wrapper/maven-wrapper@3.2.0"
		wantNodes = 4
	case "netty-tcnative":
		expected = "pkg:maven/org.apache.maven.wrapper/maven-wrapper@3.2.0"
		wantNodes = 4
	case "spring-cloud-openfeign":
		expected = "pkg:maven/org.apache.maven.wrapper/maven-wrapper@3.2.0"
		wantNodes = 2
	}
	components := map[string]inventory.Component{}
	for _, component := range result.Document.Components {
		components[component.ID] = component
	}
	count := 0
	for _, node := range result.Document.Nodes {
		if node.Purpose != inventory.PurposeBuildTool {
			continue
		}
		count++
		component := components[node.ComponentID]
		if component.PURL != expected || len(node.Evidence) != 1 || node.Evidence[0].InputSnapshot == "" || node.Evidence[0].Location == nil {
			t.Fatalf("unexpected public tool: %+v node=%+v", component, node)
		}
	}
	if count != wantNodes {
		t.Fatalf("tool occurrences=%d want=%d", count, wantNodes)
	}
	view, err := result.ForScope(inventory.Scope{ExcludeTools: true})
	if err != nil || view.Status != result.Status {
		t.Fatalf("tool scope changed coverage: %s %v", view.Status, err)
	}
	return view
}
