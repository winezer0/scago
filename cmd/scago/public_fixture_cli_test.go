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

// This daily regression uses the real input POM and Wrapper with a small
// synthetic repository. It never needs a checkout, Maven or a public response.
func TestDependencyFixtureCLIRelocation(t *testing.T) {
	const core = `<project><modelVersion>4.0.0</modelVersion><groupId>org.hamcrest</groupId><artifactId>hamcrest-core</artifactId><version>1.3</version></project>`
	const library = `<project><modelVersion>4.0.0</modelVersion><groupId>org.hamcrest</groupId><artifactId>hamcrest-library</artifactId><version>1.3</version><dependencies><dependency><groupId>org.hamcrest</groupId><artifactId>hamcrest-core</artifactId><version>1.3</version></dependency></dependencies></project>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/org/hamcrest/hamcrest-core/1.3/hamcrest-core-1.3.pom":
			fmt.Fprint(w, core)
		case "/org/hamcrest/hamcrest-library/1.3/hamcrest-library-1.3.pom":
			fmt.Fprint(w, library)
		default:
			http.NotFound(w, request)
		}
	}))
	defer server.Close()
	for _, moved := range []bool{false, true} {
		t.Run(fmt.Sprintf("moved=%v", moved), func(t *testing.T) {
			root := publicFixtureRoot(t)
			if moved {
				root = filepath.Join(t.TempDir(), "project in a new location")
				if err := os.CopyFS(root, os.DirFS(publicFixtureRoot(t))); err != nil {
					t.Fatal(err)
				}
			}
			project := publicSourceProjects()[0]
			defer verifyPublicProject(t, root, project.name, project.commit)()
			output := filepath.Join(t.TempDir(), "result.json")
			var stdout, stderr bytes.Buffer
			code := execute(context.Background(), []string{"-path", filepath.Join(root, project.name), "-repo", server.URL, "-format", inventory.FormatResultJSON, "-out", output}, &stdout, &stderr)
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var result inventory.Result
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if code != exitComplete || result.Status != inventory.StatusComplete || stdout.Len() != 0 {
				t.Fatalf("dependency fixture CLI failed: exit=%d status=%s stderr=%s", code, result.Status, &stderr)
			}
			assertPublicNativeIdentities(t, result.Document, project.name)
			dependencies := assertPublicToolScope(t, result, project.name, true)
			if len(inventory.ForMatching(dependencies.Document).Components) != 2 {
				t.Fatal("dependency fixture changed its ordinary library candidates")
			}
			if len(inventory.ForMatching(result.Document).Components) != 3 {
				t.Fatal("dependency fixture lost a library or Wrapper candidate")
			}
			assertPublicAuditViews(t, result, t.TempDir())
		})
	}
}
