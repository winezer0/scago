package mavenconfig

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
)

const sourcePOM = `<project><modelVersion>4.0.0</modelVersion><groupId>test</groupId><artifactId>app</artifactId><version>1</version><dependencies><dependency><groupId>test</groupId><artifactId>library</artifactId><version>${selected}</version></dependency></dependencies></project>`
const libraryPOM = `<project><modelVersion>4.0.0</modelVersion><groupId>test</groupId><artifactId>library</artifactId><version>2</version></project>`

func writeFixture(t *testing.T, filename, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoveryIsExplicit(t *testing.T) {
	home, install := t.TempDir(), t.TempDir()
	writeFixture(t, filepath.Join(home, ".m2", "settings.xml"), `<settings><offline>true</offline><activeProfiles><activeProfile>user</activeProfile></activeProfiles><profiles><profile><id>user</id><properties><selected>2</selected></properties></profile></profiles></settings>`)
	writeFixture(t, filepath.Join(install, "conf", "settings.xml"), `<settings><activeProfiles><activeProfile>global</activeProfile></activeProfiles></settings>`)
	writeFixture(t, filepath.Join(home, ".m2", "repository", "test", "library", "2", "library-2.pom"), libraryPOM)
	t.Setenv("MAVEN_HOME", install)
	t.Setenv("HTTP_PROXY", "http://host-proxy.invalid:5555")
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[enabled], func(t *testing.T) {
			session, err := Prepare(context.Background(), Config{UserHome: home, MavenHome: install, DiscoverHost: enabled})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			if enabled {
				if len(session.Options.Settings.Sources) != 2 || !session.Options.Settings.Sources[0].Discovered || session.Options.Repository.LocalRepository == nil {
					t.Fatal("opted-in sources not assembled")
				}
				result, err := maven.Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(sourcePOM)}}, session.Options)
				if err != nil {
					t.Fatal(err)
				}
				if result.Status != inventory.StatusComplete || len(result.Document.Components) != 1 || result.Document.Components[0].Version != "2" {
					t.Fatalf("status=%s diagnostics=%+v", result.Status, result.Document.Diagnostics)
				}
				encoded, err := json.Marshal(result)
				if err != nil {
					t.Fatal(err)
				}
				var restored inventory.Result
				if err = json.Unmarshal(encoded, &restored); err != nil {
					t.Fatal(err)
				}
				if !restored.Document.Resolution.Maven.Configuration.DiscoverHost {
					t.Fatal("discovery provenance lost")
				}
			} else {
				if len(session.Options.Settings.Sources) != 0 || session.Options.Repository.LocalRepository != nil {
					t.Fatal("disabled discovery read host configuration")
				}
				transport := session.transport
				request, err := http.NewRequest(http.MethodGet, "https://repo.invalid/resource", nil)
				if err != nil {
					t.Fatal(err)
				}
				proxy, err := transport.Proxy(request)
				if err != nil || proxy != nil {
					t.Fatal("host proxy used without opt-in")
				}
			}
			if err = session.Close(); err != nil {
				t.Fatal(err)
			}
			if err = session.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestExplicitPrivateSettingsResolveAndReadBack(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls++
		user, password, ok := request.BasicAuth()
		if !ok || user != "task-user" || password != "private-secret" {
			t.Error("missing task credentials")
			http.Error(writer, "forbidden", http.StatusForbidden)
			return
		}
		if request.URL.Path != "/test/library/2/library-2.pom" {
			t.Errorf("path=%s", request.URL.Path)
		}
		if _, err := io.WriteString(writer, libraryPOM); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	settings := filepath.Join(t.TempDir(), "settings.xml")
	writeFixture(t, settings, `<settings><mirrors><mirror><id>private</id><mirrorOf>*</mirrorOf><url>${task.repository}</url></mirror></mirrors><servers><server><id>private</id><username>task-user</username><password>${task.password}</password></server><server><id>unused</id><password>unused-secret</password></server></servers><profiles><profile><id>task</id><activation><activeByDefault>true</activeByDefault></activation><properties><selected>2</selected></properties></profile></profiles></settings>`)
	session, err := Prepare(context.Background(), Config{UserSettings: settings, Resolve: maven.ResolveOptions{Environment: inventory.MavenEnvironment{Properties: map[string]string{"task.repository": server.URL, "task.password": "private-secret"}}}})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := maven.Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(sourcePOM)}}, session.Options)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusComplete || calls != 1 {
		t.Fatalf("status=%s calls=%d diagnostics=%+v", result.Status, calls, result.Document.Diagnostics)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private-secret") || strings.Contains(string(encoded), "unused-secret") {
		t.Fatal("configuration secrets published")
	}
	var restored inventory.Result
	if err = json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	projected, err := restored.ForScope(inventory.Scope{DirectOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(projected.Document.Components) != 1 || projected.Document.Resolution.Maven.Configuration.Sources[0].SHA256 == "" {
		t.Fatal("scope projection lost candidate/configuration")
	}
}

func TestExplicitSettingsFailureAndCancellation(t *testing.T) {
	for _, test := range []struct{ name, content string }{
		{"invalid XML", `<settings><servers>secret-input`},
		{"encrypted password", `<settings><servers><server><id>x</id><password>{encrypted-secret}</password></server></servers></settings>`},
		{"missing local", `<settings><localRepository>${unprovided.path}</localRepository></settings>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "settings.xml")
			writeFixture(t, filename, test.content)
			session, err := Prepare(context.Background(), Config{UserSettings: filename})
			if err == nil || session != nil {
				if session != nil {
					session.Close()
				}
				t.Fatal("invalid settings accepted")
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatal("error disclosed input")
			}
		})
	}
	if _, err := Prepare(context.Background(), Config{UserSettings: filepath.Join(t.TempDir(), "missing.xml")}); err == nil {
		t.Fatal("explicit missing settings silently ignored")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Prepare(ctx, Config{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
}

func TestSettingsLayerPrecedenceAndProjectOwnership(t *testing.T) {
	root := t.TempDir()
	global, project, user := filepath.Join(root, "global.xml"), filepath.Join(root, "project.xml"), filepath.Join(root, "user.xml")
	writeFixture(t, global, `<settings><profiles><profile><id>shared</id><properties><selected>1</selected></properties></profile></profiles><activeProfiles><activeProfile>shared</activeProfile></activeProfiles></settings>`)
	writeFixture(t, project, `<settings><localRepository>ignored</localRepository><servers><server><id>ignored</id><password>ignored-secret</password></server></servers><profiles><profile><id>shared</id><properties><selected>9</selected></properties></profile></profiles></settings>`)
	writeFixture(t, user, `<settings><profiles><profile><id>shared</id><properties><selected>2</selected></properties></profile></profiles></settings>`)
	session, err := Prepare(context.Background(), Config{GlobalSettings: global, ProjectSettings: project, UserSettings: user})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if session.Options.Repository.LocalRepository != nil || len(session.Options.Settings.Routing.Servers) != 0 || len(session.Options.Settings.Profiles) != 1 || !strings.Contains(session.Options.Settings.Profiles[0].Content, "<selected>2</selected>") {
		t.Fatal("settings precedence/ownership incorrect")
	}
	if len(session.Options.Settings.Sources) != 3 {
		t.Fatal("source provenance lost")
	}
}
