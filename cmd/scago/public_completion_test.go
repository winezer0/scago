package main

import (
	"os"
	"testing"

	"github.com/winezer0/scago/inventory"
)

// TestPublicCompletionProjects extends the public corpus without changing the
// original nine-checkout prerequisite. Both suites share execution, provenance,
// read-back, target isolation and standard-export assertions.
func TestPublicCompletionProjects(t *testing.T) {
	root := os.Getenv("SCAGO_PUBLIC_MAVEN_COMPLETION_SOURCES")
	if root == "" {
		t.Skip("set SCAGO_PUBLIC_MAVEN_COMPLETION_SOURCES to the pinned additional checkouts")
	}
	testPublicTargetEnvironments(t, root, map[string]string{
		"commons-text":   "2c2d0818b0540c59f055f5174db51d0574af46da",
		"maven-resolver": "5550317b3b035bed4101caf7615ed1f9926263a9",
	}, []string{"commons-text", "maven-resolver"})
}

func assertPublicCompletionGraph(t *testing.T, name string, result inventory.Result) {
	t.Helper()
	switch name {
	case "commons-text":
		assertCommonsTextConditionalVersions(t, result)
		node := sourceNode(t, result.Document, "pom.xml", "commons-lang3", "3.14.0")
		if node.Directness != inventory.DirectnessDirect {
			t.Fatal("literal production dependency became transitive")
		}
		production, err := result.ForScope(inventory.Scope{ExcludeDev: true, ExcludeTools: true})
		if err != nil {
			t.Fatal(err)
		}
		matching := inventory.ForMatching(production.Document)
		if len(matching.Components) != 1 || matching.Components[0].PURL != "pkg:maven/org.apache.commons/commons-lang3@3.14.0" {
			t.Fatal("test dependency leaked into production or production dependency disappeared")
		}
	case "maven-resolver":
		assertResolverSourceEntries(t, result.Document)
		for _, component := range result.Document.Components {
			if component.Namespace == "org.apache.maven.resolver.demo.mresolver345" {
				t.Fatal("embedded .pom repository fixtures became source entry points")
			}
		}
		module := "maven-resolver-transport-http/pom.xml"
		codec := sourceNode(t, result.Document, module, "commons-codec", "1.17.1")
		if codec.Directness != inventory.DirectnessDirect {
			t.Fatal("explicit runtime override disappeared")
		}
		guava := sourceNode(t, result.Document, module, "guava", "33.1.0-jre")
		if guava.Directness != inventory.DirectnessTransitive {
			t.Fatal("managed Guava lost its transitive role")
		}
		sourceNode(t, result.Document, module, "javax.inject", "1")
		reactor := sourceNode(t, result.Document, "maven-resolver-impl/pom.xml", "maven-resolver-named-locks", "1.9.22")
		if len(reactor.Evidence) == 0 || reactor.Evidence[0].Location == nil || reactor.Evidence[0].Location.Path != "maven-resolver-named-locks/pom.xml" {
			t.Fatal("source reactor dependency borrowed a repository descriptor")
		}
		guice := sourceNode(t, result.Document, module, "guice", "6.0.0")
		requirePublicOccurrenceEdge(t, result.Document, guice, guava)
	}
}

func assertResolverSourceEntries(t *testing.T, document inventory.Document) {
	t.Helper()
	if document.Analysis == nil || len(document.Analysis.Projects) != 2 || len(document.Graphs) != 19 {
		t.Fatal("source discovery lost its two entries or nineteen module graphs")
	}
	entries := map[string]int{
		"pom.xml": 18,
		"maven-resolver-demos/maven-resolver-demo-maven-plugin/src/it/resolve-artifact/pom.xml": 1,
	}
	for _, project := range document.Analysis.Projects {
		if len(project.Modules) != entries[project.Entry] || !project.SelectionComplete || project.Status != inventory.StatusComplete {
			t.Fatalf("source entry selection changed: %+v", project)
		}
		delete(entries, project.Entry)
	}
	if len(entries) != 0 {
		t.Fatal("an independent source entry disappeared")
	}
}

func assertCommonsTextConditionalVersions(t *testing.T, result inventory.Result) {
	t.Helper()
	document := result.Document
	current := sourceNode(t, document, "pom.xml", "js", "22.3.5")
	if document.Resolution.Maven.Environment.JDK != "" {
		if len(document.Graphs) != 1 || current.Context["scenario"] != "Java 17" {
			t.Fatal("explicit JDK target was not isolated")
		}
		return
	}
	previous := sourceNode(t, document, "pom.xml", "js", "22.0.0.2")
	if len(document.Graphs) != 2 || previous.GraphID == current.GraphID || previous.Context["scenario"] != "Java >=7 && !(jdk=[11,))" || current.Context["scenario"] != "Java >=7 && jdk=[11,)" {
		t.Fatal("JDK-dependent versions lost their separate activation branches")
	}
	declarations := map[string][]inventory.Declaration{}
	for _, component := range document.Components {
		for _, declaration := range component.Declarations {
			declarations[declaration.NodeID] = append(declarations[declaration.NodeID], declaration)
		}
	}
	for _, node := range []inventory.Node{previous, current} {
		found := false
		for _, declaration := range declarations[node.ID] {
			if declaration.Version == "${graalvm.version}" && len(declaration.Conditions) == 1 && declaration.Conditions[0] == node.Context["scenario"] {
				found = true
			}
		}
		if !found {
			t.Fatal("conditional version lost its original expression or condition")
		}
	}
}

func requirePublicOccurrenceEdge(t *testing.T, document inventory.Document, from, to inventory.Node) {
	t.Helper()
	for _, relation := range document.Relations {
		if relation.From == from.ID && relation.To == to.ID && relation.Relationship == inventory.RelationshipDependsOn {
			return
		}
	}
	t.Fatalf("missing occurrence edge %s -> %s", from.OriginalRef, to.OriginalRef)
}
