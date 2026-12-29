package main

import (
	"testing"

	"github.com/winezer0/scago/inventory"
)

func assertNativeAndBOMProject(t *testing.T, name string, result inventory.Result) {
	t.Helper()
	doc := result.Document
	for _, component := range doc.Components {
		if component.Name == "maven-wrapper" {
			t.Fatal("Maven wrapper tooling was confused with a project dependency")
		}
	}
	if name == "netty-tcnative" {
		for _, module := range []string{"openssl-dynamic", "openssl-static", "boringssl-static", "libressl-static"} {
			node := sourceNode(t, doc, module+"/pom.xml", "netty-tcnative-classes", "2.0.65.Final")
			if node.Project || len(node.Evidence) != 1 || node.Evidence[0].Location.Path != "openssl-classes/pom.xml" {
				t.Fatalf("native module failed to consume the source reactor classes: %+v", node)
			}
		}
		found := false
		for _, component := range doc.Components {
			if component.Name != "netty-jni-util" {
				continue
			}
			if component.PURL != "pkg:maven/io.netty/netty-jni-util@0.0.9.Final?classifier=sources" {
				t.Fatalf("source classifier was lost: %+v", component)
			}
			for _, declaration := range component.Declarations {
				if declaration.Optional == nil || !*declaration.Optional || declaration.EffectiveScope != "compile" {
					t.Fatalf("inherited direct optional dependency changed: %+v", declaration)
				}
			}
			found = true
		}
		production, err := result.ForScope(inventory.Scope{ExcludeDev: true})
		if err != nil || !found || len(production.Document.Components) != 1 || production.Document.Components[0].Name != "netty-jni-util" {
			t.Fatalf("test tooling leaked into native production inventory: error=%v components=%d", err, len(production.Document.Components))
		}
		return
	}
	core, starter := "spring-cloud-openfeign-core/pom.xml", "spring-cloud-starter-openfeign/pom.xml"
	native := map[string]bool{
		"pkg:maven/io.netty/netty-resolver-dns-native-macos@4.1.110.Final?classifier=osx-x86_64": false,
		"pkg:maven/io.netty/netty-transport-native-epoll@4.1.110.Final?classifier=linux-x86_64":  false,
	}
	for _, component := range doc.Components {
		if _, exists := native[component.PURL]; exists {
			native[component.PURL] = true
		}
	}
	for purl, present := range native {
		if !present {
			t.Fatalf("published native dependency classifier was lost: %s", purl)
		}
	}
	consumed := sourceNode(t, doc, starter, "spring-cloud-openfeign-core", "4.1.2")
	if consumed.Project || len(consumed.Evidence) != 1 || consumed.Evidence[0].Location.Path != core {
		t.Fatalf("starter did not consume the source reactor core: %+v", consumed)
	}
	for _, module := range []string{core, starter, "docs/pom.xml"} {
		sourceNode(t, doc, module, "feign-core", "13.2.1")
		sourceNode(t, doc, module, "spring-cloud-commons", "4.1.3")
		sourceNode(t, doc, module, "spring-boot", "3.2.6")
	}
	optional := sourceNode(t, doc, core, "feign-hc5", "13.2.1")
	optionalIDs := map[string]bool{}
	for _, component := range doc.Components {
		if component.Name == "feign-hc5" {
			optionalIDs[component.ID] = true
		}
		for _, declaration := range component.Declarations {
			if declaration.NodeID == optional.ID && (declaration.Optional == nil || !*declaration.Optional) {
				t.Fatal("direct optional Feign adapter was lost")
			}
		}
	}
	for _, node := range doc.Nodes {
		if optionalIDs[node.ComponentID] && node.Context["module"] != core {
			t.Fatalf("optional adapter propagated into a consumer module: %+v", node)
		}
	}
	production, err := result.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil || production.Status != inventory.StatusComplete {
		t.Fatal("production projection lost BOM or coverage", err)
	}
	sourceNode(t, production.Document, starter, "feign-core", "13.2.1")
	for _, component := range production.Document.Components {
		if component.Name == "spring-boot-starter-test" || component.Name == "spring-cloud-test-support" {
			t.Fatalf("test-only dependency survived explicit production scope: %+v", component)
		}
	}
}
