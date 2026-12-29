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
	"sync/atomic"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestRemoteCLIReactorBOMProfileAndSavedGraph(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"pom.xml":          pom("root", "1", `<packaging>pom</packaging><modules><module>consumer</module><module>bom</module></modules><dependencyManagement><dependencies>`+dep("bom", "1", `<type>pom</type><scope>import</scope>`)+`</dependencies></dependencyManagement><profiles><profile><id>linux</id><activation><os><name>Linux</name></os></activation><dependencyManagement><dependencies>`+dep("target", "3", `<scope>runtime</scope>`)+`</dependencies></dependencyManagement></profile></profiles>`),
		"consumer/pom.xml": `<project><parent><groupId>g</groupId><artifactId>root</artifactId><version>1</version></parent><artifactId>consumer</artifactId><dependencies>` + dep("target", "", "") + `</dependencies></project>`,
		"bom/pom.xml":      pom("bom", "1", `<packaging>pom</packaging><dependencyManagement><dependencies>`+dep("target", "2", "")+`</dependencies></dependencyManagement>`),
		"environment.json": `{"jdk":"17","os":{"name":"Linux"}}`,
	}
	for name, body := range files {
		filename := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var unexpected atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/g/target/3/target-3.pom":
			fmt.Fprint(w, pom("target", "3", `<dependencies>`+dep("leaf", "2", "")+`</dependencies>`))
		case "/g/leaf/2/leaf-2.pom":
			fmt.Fprint(w, pom("leaf", "2", ""))
		default:
			unexpected.Add(1)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	output := filepath.Join(t.TempDir(), "result.json")
	var stdout, stderr bytes.Buffer
	code := execute(context.Background(), []string{"-path", root, "-repo", server.URL, "-" + inventory.FlagMavenEnvironment, filepath.Join(root, "environment.json"), "-format", inventory.FormatResultJSON, "-out", output}, &stdout, &stderr)
	if code != exitComplete || stdout.Len() != 0 || unexpected.Load() != 0 {
		t.Fatalf("exit=%d unexpected requests=%d stderr=%s", code, unexpected.Load(), &stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var result inventory.Result
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusComplete || len(result.Document.ProjectComponents) != 3 || len(result.Document.Components) != 2 || len(result.Document.Relations) != 2 {
		t.Fatalf("status=%s projects=%d components=%d relations=%d", result.Status, len(result.Document.ProjectComponents), len(result.Document.Components), len(result.Document.Relations))
	}
	for _, component := range result.Document.Components {
		want := map[string]string{"target": "3", "leaf": "2"}[component.Name]
		if component.Version != want || len(component.Declarations) != 1 || component.Declarations[0].EffectiveScope != "runtime" {
			t.Fatalf("incorrect inherited profile/BOM/graph selection: %+v", component)
		}
	}
	if len(inventory.DeclarationResolutions(result.Document)) == 0 {
		t.Fatal("saved result lost the versionless dependency decision")
	}
}

func TestCLIExtensionCoverageAndSavedEvidence(t *testing.T) {
	for _, kind := range []string{"core", "plugin"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			body := `<dependencies>` + dep("leaf", "1", "") + `</dependencies>`
			if kind == "plugin" {
				body += `<build><plugins><plugin><groupId>g</groupId><artifactId>extension</artifactId><version>1</version><extensions>true</extensions></plugin></plugins></build>`
			}
			if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(pom("app", "1", body)), 0600); err != nil {
				t.Fatal(err)
			}
			if kind == "core" {
				if err := os.Mkdir(filepath.Join(root, ".mvn"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, ".mvn", "extensions.xml"), []byte(`<extensions><extension><groupId>g</groupId><artifactId>extension</artifactId><version>1</version></extension></extensions>`), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var unexpected atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path != "/g/leaf/1/leaf-1.pom" {
					unexpected.Add(1)
					http.NotFound(w, req)
					return
				}
				fmt.Fprint(w, pom("leaf", "1", ""))
			}))
			defer server.Close()
			output := filepath.Join(t.TempDir(), "result.json")
			var stdout, stderr bytes.Buffer
			code := execute(context.Background(), []string{"-path", root, "-repo", server.URL, "-exclude-dev", "-format", inventory.FormatResultJSON, "-out", output}, &stdout, &stderr)
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var result inventory.Result
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if code != exitPartial || result.Status != inventory.StatusPartial || len(result.Document.Components) != 1 || unexpected.Load() != 0 {
				t.Fatalf("extension coverage lost or executable fetched: exit=%d unexpected=%d stderr=%s", code, unexpected.Load(), &stderr)
			}
			found := false
			for _, issue := range result.AllDiagnostics() {
				found = found || issue.Code == "mvn_extension_not_executed" && issue.Incomplete() && len(issue.Evidence) == 1 && issue.Evidence[0].InputSnapshot != ""
			}
			if !found {
				t.Fatal("persisted extension source evidence missing")
			}
		})
	}
}
