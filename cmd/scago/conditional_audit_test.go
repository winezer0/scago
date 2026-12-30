package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
)

func TestCLIEmptyProductionAuditViews(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/g/dev/1/dev-1.pom" {
			fmt.Fprint(w, pom("dev", "1", ""))
			return
		}
		http.NotFound(w, request)
	}))
	defer server.Close()
	root := t.TempDir()
	input := pom("app", "1", `<dependencies>`+dep("dev", "1", `<scope>test</scope>`)+`</dependencies>`)
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := execute(context.Background(), []string{"-path", root, "-repo", server.URL, "-format", inventory.FormatResultJSON}, &stdout, &stderr)
	var result inventory.Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if code != exitComplete || result.Status != inventory.StatusComplete || len(inventory.ForMatching(result.Document).Components) != 1 {
		t.Fatalf("test-only analysis failed: exit=%d status=%s stderr=%s", code, result.Status, &stderr)
	}
	production, err := result.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil || production.Status != inventory.StatusComplete || len(inventory.ForMatching(production.Document).Components) != 0 {
		t.Fatalf("empty production scope changed: status=%s error=%v", production.Status, err)
	}
	assertPublicAuditViews(t, result, t.TempDir())
	result.Status = inventory.StatusPartial
	result.Diagnostics = append(result.Diagnostics, inventory.Diagnostic{Code: inventory.DiagnosticCoverageUnknown, Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete})
	assertPublicAuditViews(t, result, t.TempDir())
}

// This exercises the actual CLI, persistence, declaration queries, audit scope
// and standard export. Unknown target conditions must never discard a version
// eligible for a downstream vulnerability query or combine mutually exclusive paths.
func TestCLIConditionalVersionsSurviveAuditViews(t *testing.T) {
	models := map[string]string{
		"/g/left/1/left-1.pom":         pom("left", "1", `<dependencies>`+dep("leaf", "99", "")+`</dependencies>`),
		"/g/dev/1/dev-1.pom":           pom("dev", "1", `<dependencies>`+dep("dev-leaf", "1", "")+`</dependencies>`),
		"/g/leaf/1/leaf-1.pom":         pom("leaf", "1", ""),
		"/g/leaf/2/leaf-2.pom":         pom("leaf", "2", ""),
		"/g/leaf/99/leaf-99.pom":       pom("leaf", "99", ""),
		"/g/dev-leaf/1/dev-leaf-1.pom": pom("dev-leaf", "1", ""),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if body, exists := models[request.URL.Path]; exists {
			fmt.Fprint(w, body)
			return
		}
		http.NotFound(w, request)
	}))
	defer server.Close()
	root := t.TempDir()
	input := pom("app", "1", `<properties><leaf.version>1</leaf.version></properties><dependencies>`+
		dep("left", "1", "")+dep("leaf", "${leaf.version}", "")+dep("dev", "1", `<scope>test</scope>`)+`</dependencies>`+
		`<profiles><profile><id>alternate</id><activation><property><name>env.AUDIT_FLAVOR</name><value>alternate</value></property></activation><properties><leaf.version>2</leaf.version></properties></profile></profiles>`)
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		args []string
		want []string
	}{
		{"full", nil, []string{"dev@1", "dev-leaf@1", "leaf@1", "leaf@2", "left@1"}},
		{"production", []string{"-exclude-dev"}, []string{"leaf@1", "leaf@2", "left@1"}},
		{"direct", []string{"-direct-only"}, []string{"dev@1", "leaf@1", "leaf@2", "left@1"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "result.json")
			args := append([]string{"-path", root, "-repo", server.URL, "-format", inventory.FormatResultJSON, "-out", output}, test.args...)
			var stdout, stderr bytes.Buffer
			code := execute(context.Background(), args, &stdout, &stderr)
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var result inventory.Result
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if code != exitComplete || stdout.Len() != 0 || result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 {
				for _, issue := range result.AllDiagnostics() {
					if issue.Incomplete() {
						t.Logf("coverage gap: %+v", issue)
					}
				}
				t.Fatalf("conditional coverage lost: exit=%d status=%s graphs=%d stderr=%s", code, result.Status, len(result.Document.Graphs), &stderr)
			}
			assertAuditCandidates(t, inventory.ForMatching(result.Document), test.want)
			assertConditionalLeafPaths(t, result.Document)
			assertConditionalDeclarationQueries(t, result.Document)
			assertPublicAuditViews(t, result, t.TempDir())
			t.Run("unattributed coverage gap", func(t *testing.T) {
				partial := result
				partial.Status = inventory.StatusPartial
				partial.Diagnostics = append([]inventory.Diagnostic(nil), result.Diagnostics...)
				partial.Diagnostics = append(partial.Diagnostics, inventory.Diagnostic{Code: inventory.DiagnosticCoverageUnknown, Message: "Unresolved external metadata", Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete})
				assertPublicAuditViews(t, partial, t.TempDir())
			})
			encoded, err := sbom.MarshalCycloneDX(result.Document)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := sbom.Parse(encoded, sbom.FormatCycloneDXJSON, "", 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			assertAuditCandidates(t, inventory.ForMatching(parsed.Document), test.want)
			assertConditionalLeafPaths(t, parsed.Document)
			var cdxOutput, cdxStderr bytes.Buffer
			cdxArgs := append([]string{"-path", root, "-repo", server.URL, "-format", sbom.FormatCycloneDXJSON}, test.args...)
			if code := execute(context.Background(), cdxArgs, &cdxOutput, &cdxStderr); code != exitComplete || cdxStderr.String() != cycloneDXAuditMessage+"\n" {
				t.Fatalf("standard CLI export lost its audit boundary: code=%d stderr=%s", code, &cdxStderr)
			}
			var cdx struct {
				Properties []struct{ Name, Value string }
			}
			if err := json.Unmarshal(cdxOutput.Bytes(), &cdx); err != nil {
				t.Fatal(err)
			}
			properties := map[string]string{}
			for _, property := range cdx.Properties {
				properties[property.Name] = property.Value
			}
			if properties["scago:projection"] != "conditional-candidates" || properties["scago:analysis-status"] != "complete" {
				t.Fatalf("candidate union presented without a condition boundary: %v", properties)
			}
		})
	}
}

func assertAuditCandidates(t *testing.T, document inventory.Document, want []string) {
	t.Helper()
	got, expected := map[string]bool{}, map[string]bool{}
	for _, component := range document.Components {
		got[component.Name+"@"+component.Version] = true
	}
	for _, value := range want {
		expected[value] = true
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("audit candidates=%v want=%v", got, expected)
	}
}

func assertConditionalLeafPaths(t *testing.T, document inventory.Document) {
	t.Helper()
	components, children := map[string]inventory.Component{}, map[string][]string{}
	for _, values := range [][]inventory.Component{document.Components, document.ProjectComponents} {
		for _, component := range values {
			components[component.ID] = component
		}
	}
	nodes := map[string]inventory.Node{}
	for _, node := range document.Nodes {
		nodes[node.ID] = node
	}
	for _, relation := range document.Relations {
		children[relation.From] = append(children[relation.From], relation.To)
	}
	roots := 0
	for _, root := range document.Nodes {
		if !root.Project {
			continue
		}
		roots++
		seen, versions := map[string]bool{}, map[string]bool{}
		pending := []string{root.ID}
		for len(pending) > 0 {
			id := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if seen[id] {
				continue
			}
			seen[id] = true
			component := components[nodes[id].ComponentID]
			if component.Name == "leaf" {
				versions[component.Version] = true
			}
			pending = append(pending, children[id]...)
		}
		if len(versions) != 1 || versions["99"] {
			t.Fatalf("mutually exclusive versions mixed under root %s: %v", root.ID, versions)
		}
	}
	if roots != 2 {
		t.Fatalf("independent conditional roots=%d want=2", roots)
	}
}

func assertConditionalDeclarationQueries(t *testing.T, document inventory.Document) {
	t.Helper()
	nodes, scenarios := map[string]inventory.Node{}, map[string]bool{}
	for _, node := range document.Nodes {
		nodes[node.ID] = node
	}
	queries := inventory.DeclarationResolutions(document)
	for _, component := range document.Components {
		if component.Name != "leaf" {
			continue
		}
		for _, declaration := range component.Declarations {
			query, exists := queries[declaration.ID]
			if !exists || query.Conflict || query.Excluded || query.Version != component.Version || query.PURL != component.PURL || query.NodeID != declaration.NodeID {
				t.Fatalf("conditional version query corrupted: %+v declaration=%+v", query, declaration)
			}
			scenario := nodes[query.NodeID].Context[inventory.ContextScenario]
			if len(declaration.Conditions) != 1 || declaration.Conditions[0] != scenario {
				t.Fatalf("version query lost its condition: %+v", declaration)
			}
			scenarios[scenario] = true
		}
	}
	if len(scenarios) != 2 {
		t.Fatalf("conditional version decisions lost: %v", scenarios)
	}
}
