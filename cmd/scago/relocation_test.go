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
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestCLIRelocationPersistsCanonicalGraph(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(fmt.Sprint(missing), func(t *testing.T) {
			models := map[string]string{
				"/g/old/1/old-1.pom":         pom("old", "1", `<distributionManagement><relocation><artifactId>current</artifactId><version>2</version></relocation></distributionManagement>`),
				"/g/current/2/current-2.pom": pom("current", "2", ""),
			}
			if missing {
				delete(models, "/g/current/2/current-2.pom")
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if body, ok := models[req.URL.Path]; ok {
					fmt.Fprint(w, body)
					return
				}
				http.NotFound(w, req)
			}))
			defer server.Close()
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(pom("app", "1", `<dependencies>`+dep("old", "1", "")+`</dependencies>`)), 0600); err != nil {
				t.Fatal(err)
			}
			for _, format := range []string{inventory.FormatJSON, inventory.FormatResultJSON} {
				output := filepath.Join(t.TempDir(), "result.json")
				var stdout, stderr bytes.Buffer
				code := execute(context.Background(), []string{"-path", root, "-repo", server.URL, "-format", format, "-out", output}, &stdout, &stderr)
				data, err := os.ReadFile(output)
				if err != nil {
					t.Fatal(err)
				}
				var doc inventory.Document
				if format == inventory.FormatJSON {
					doc, err = inventory.Unmarshal(data)
				} else {
					var result inventory.Result
					err = json.Unmarshal(data, &result)
					doc = result.Document
				}
				wantCode := exitComplete
				if missing {
					wantCode = exitPartial
				}
				if err != nil || code != wantCode || len(doc.Components) != 1 || doc.Components[0].PURL != "pkg:maven/g/current@2" || len(doc.Relations) != 1 {
					t.Fatalf("code=%d error=%v stderr=%s components=%+v", code, err, &stderr, doc.Components)
				}
				found := false
				for _, decision := range doc.Decisions {
					found = found || decision.Kind == inventory.DecisionReplacement && decision.ValueKind == inventory.DecisionValuePackage && decision.Original == "pkg:maven/g/old@1" && decision.Effective == "pkg:maven/g/current@2"
				}
				if !found {
					t.Fatal("replacement decision lost on persisted CLI readback")
				}
				component := doc.Components[0]
				resolved := inventory.DeclarationResolutions(doc)[component.Declarations[0].ID]
				if resolved.Conflict || resolved.Version != "2" || resolved.PURL != component.PURL || resolved.ComponentID != component.ID || resolved.NodeID != component.Declarations[0].NodeID {
					t.Fatalf("persisted shared resolution=%+v", resolved)
				}
			}
		})
	}
}

// The relocation POM is the unmodified published artifact from Maven's guide.
// The consumer is synthetic because a source project root is not relocated.
func TestPublicRelocation(t *testing.T) {
	if os.Getenv("SCAGO_PUBLIC_MAVEN_TEST") != "1" {
		t.Skip("set SCAGO_PUBLIC_MAVEN_TEST=1 for online Maven relocation acceptance")
	}
	repository := os.Getenv("SCAGO_PUBLIC_MAVEN_REPO")
	if repository == "" {
		repository = centralURL
	}
	root := t.TempDir()
	const source = `<project><modelVersion>4.0.0</modelVersion><groupId>fixture</groupId><artifactId>consumer</artifactId><version>1</version><dependencies><dependency><groupId>ant</groupId><artifactId>ant</artifactId><version>1.7.0</version></dependency></dependencies></project>`
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	result, code, stderr := runRemoteCLI(t, root, repository, "-timeout", "3m")
	if code != exitComplete || result.Status != inventory.StatusComplete {
		t.Fatalf("code=%d status=%s stderr=%s diagnostics=%+v", code, result.Status, stderr, result.AllDiagnostics())
	}
	found, decisionFound := false, false
	for _, component := range result.Document.Components {
		if component.Namespace == "ant" {
			t.Fatal("retired coordinate retained as an effective component")
		}
		found = found || component.PURL == "pkg:maven/org.apache.ant/ant@1.7.0"
	}
	for _, decision := range result.Document.Decisions {
		decisionFound = decisionFound || decision.Kind == inventory.DecisionReplacement && decision.ValueKind == inventory.DecisionValuePackage && decision.Original == "pkg:maven/ant/ant@1.7.0" && decision.Effective == "pkg:maven/org.apache.ant/ant@1.7.0"
	}
	if !found || !decisionFound {
		t.Fatalf("public relocation missing: components=%+v decisions=%+v", result.Document.Components, result.Document.Decisions)
	}
	for _, component := range result.Document.Components {
		if component.PURL != "pkg:maven/org.apache.ant/ant@1.7.0" {
			continue
		}
		value := inventory.DeclarationResolutions(result.Document)[component.Declarations[0].ID]
		if value.Conflict || value.PURL != component.PURL || value.Version != "1.7.0" {
			t.Fatalf("public relocation query=%+v", value)
		}
	}
	t.Logf("public relocation complete: components=%d nodes=%d relations=%d", len(result.Document.Components), len(result.Document.Nodes), len(result.Document.Relations))
}
