package maven_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenrepo"
)

// The consuming engine uses only exported scago APIs and an explicit repository.
// Intermediate descriptors, root management and final graph winners must remain
// consistent after the full result is saved, read and bound to a host engine.
func TestSDKRelocationResolutionContract(t *testing.T) {
	const dependencies = `<dependencies><dependency><groupId>g</groupId><artifactId>old</artifactId><version>1</version></dependency></dependencies>`
	const managed = `<dependencyManagement><dependencies><dependency><groupId>g</groupId><artifactId>middle</artifactId><version>2</version></dependency></dependencies></dependencyManagement>`
	const bridge = `<dependencies><dependency><groupId>g</groupId><artifactId>bridge</artifactId><version>1</version></dependency></dependencies>`
	const rename = `<distributionManagement><relocation><artifactId>current</artifactId></relocation></distributionManagement>`
	const versionMove = `<distributionManagement><relocation><version>2</version></relocation></distributionManagement>`
	for _, test := range []struct {
		name, body, target, version, raw, status string
		models                                   map[string]string
	}{
		{"same version rename", dependencies, "pkg:maven/g/current@1", "1", "1", inventory.StatusComplete,
			map[string]string{"old/1": rename, "current/1": ""}},
		{"version only", dependencies, "pkg:maven/g/old@2", "2", "1", inventory.StatusComplete,
			map[string]string{"old/1": versionMove, "old/2": ""}},
		{"property declaration", `<properties><requested>1</requested></properties><dependencies><dependency><groupId>g</groupId><artifactId>old</artifactId><version>${requested}</version></dependency></dependencies>`, "pkg:maven/g/current@1", "1", "${requested}", inventory.StatusComplete,
			map[string]string{"old/1": rename, "current/1": ""}},
		{"management between redirects", managed + bridge, "pkg:maven/g/current@3", "3", "1", inventory.StatusComplete,
			map[string]string{"bridge/1": dependencies, "old/1": `<distributionManagement><relocation><artifactId>middle</artifactId></relocation></distributionManagement>`, "middle/1": "", "middle/2": `<distributionManagement><relocation><artifactId>current</artifactId><version>3</version></relocation></distributionManagement>`, "current/3": ""}},
		{"nearest first winner", `<dependencies><dependency><groupId>g</groupId><artifactId>current</artifactId><version>2</version></dependency><dependency><groupId>g</groupId><artifactId>old</artifactId><version>1</version></dependency></dependencies>`, "pkg:maven/g/current@2", "2", "1", inventory.StatusComplete,
			map[string]string{"old/1": rename, "current/1": "", "current/2": ""}},
		{"classifier retained", `<dependencies><dependency><groupId>g</groupId><artifactId>old</artifactId><version>1</version><type>test-jar</type></dependency></dependencies>`, "pkg:maven/g/current@1?classifier=tests", "1", "1", inventory.StatusComplete,
			map[string]string{"old/1": rename, "current/1": ""}},
		{"known replacement with missing descriptor", dependencies, "pkg:maven/g/current@1", "1", "1", inventory.StatusPartial,
			map[string]string{"old/1": rename}},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := sdkRepository(t, test.models)
			files := fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(sdkPOM("app", "1", test.body))}}
			result, err := maven.Resolve(context.Background(), files, maven.ResolveOptions{
				Repository:  maven.Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "public", URL: server.URL}}}, Fetch: mavenrepo.HTTPFetcher(server.Client())},
				Environment: inventory.MavenEnvironment{JDK: "17"},
			})
			if err != nil || result.Status != test.status {
				t.Fatalf("error=%v status=%s diagnostics=%+v", err, result.Status, result.AllDiagnostics())
			}
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var read inventory.Result
			if err := json.Unmarshal(data, &read); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(inventory.DeclarationResolutions(result.Document), inventory.DeclarationResolutions(read.Document)) {
				t.Fatal("saved result changed declaration resolutions")
			}
			doc := inventory.WithOrigin(read.Document, inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: "host-engine"})
			assertSDKOutcome(t, doc, test.target, test.version, test.raw)
			for _, decision := range doc.Decisions {
				if decision.ValueKind != inventory.DecisionValuePackage && decision.ValueKind != inventory.DecisionValueVersion {
					t.Fatalf("Maven decision has unspecified value semantics: %+v", decision)
				}
			}
		})
	}
}

func sdkPOM(name, version, body string) string {
	return fmt.Sprintf(`<project><modelVersion>4.0.0</modelVersion><groupId>g</groupId><artifactId>%s</artifactId><version>%s</version>%s</project>`, name, version, body)
}

func sdkRepository(t *testing.T, models map[string]string) *httptest.Server {
	t.Helper()
	resources := map[string]string{}
	for key, body := range models {
		name, version, valid := strings.Cut(key, "/")
		if !valid {
			t.Fatalf("invalid fixture key %s", key)
		}
		resources[fmt.Sprintf("/g/%s/%s/%s-%s.pom", name, version, name, version)] = sdkPOM(name, version, body)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if body, exists := resources[req.URL.Path]; exists {
			fmt.Fprint(w, body)
			return
		}
		http.NotFound(w, req)
	}))
	t.Cleanup(server.Close)
	return server
}

func assertSDKOutcome(t *testing.T, document inventory.Document, target, version, raw string) {
	t.Helper()
	resolutions := inventory.DeclarationResolutions(document)
	found := false
	for _, component := range document.Components {
		if component.PURL != target {
			continue
		}
		for _, declaration := range component.Declarations {
			if declaration.SubjectPURL == "" {
				continue
			}
			found = true
			value := resolutions[declaration.ID]
			if value.Conflict || value.Version != version || value.PURL != target || value.ComponentID != component.ID || value.NodeID != declaration.NodeID || declaration.Version != raw {
				t.Fatalf("SDK query disagrees with graph: declaration=%+v query=%+v", declaration, value)
			}
		}
	}
	if !found {
		t.Fatalf("no relocated declaration for %s", target)
	}
}
