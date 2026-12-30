package mavenconfig

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenrepo"
)

// Exercise configuration composition through the public resolver and persisted
// audit view, rather than testing routing and snapshot parsing in isolation.
func TestSnapshotLocalMirrorProxyAudit(t *testing.T) {
	const metadata = `<metadata><groupId>test</groupId><artifactId>library</artifactId><version>1-SNAPSHOT</version><versioning><snapshotVersions><snapshotVersion><extension>pom</extension><value>1-20261229.010203-2</value><updated>20261229010203</updated></snapshotVersion></snapshotVersions></versioning></metadata>`
	const library = `<project><modelVersion>4.0.0</modelVersion><groupId>test</groupId><artifactId>library</artifactId><version>1-SNAPSHOT</version><dependencies><dependency><groupId>test</groupId><artifactId>leaf</artifactId><version>2</version></dependency></dependencies></project>`
	const leaf = `<project><modelVersion>4.0.0</modelVersion><groupId>test</groupId><artifactId>leaf</artifactId><version>2</version></project>`
	for _, test := range []struct {
		name                        string
		offline, localLeaf, missing bool
		status                      string
	}{
		{"offline complete", true, true, false, inventory.StatusComplete},
		{"authenticated mirror through proxy", false, false, false, inventory.StatusComplete},
		{"offline missing transitive", true, false, false, inventory.StatusPartial},
		{"mirror missing transitive", false, false, true, inventory.StatusPartial},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				user, password, ok := r.BasicAuth()
				if !ok || user != "task" || password != "fixture-secret" || r.URL.Host != "mirror.invalid" || r.URL.Path != "/test/leaf/2/leaf-2.pom" {
					t.Errorf("incorrect route or credential selection: %s", r.URL)
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				if test.missing {
					http.NotFound(w, r)
					return
				}
				if _, err := io.WriteString(w, leaf); err != nil {
					t.Error(err)
				}
			}))
			defer proxy.Close()
			local := fstest.MapFS{
				"test/library/1-SNAPSHOT/maven-metadata-central.xml":      {Data: []byte(metadata)},
				"test/library/1-SNAPSHOT/library-1-20261229.010203-2.pom": {Data: []byte(library)},
			}
			if test.localLeaf {
				local["test/leaf/2/leaf-2.pom"] = &fstest.MapFile{Data: []byte(leaf)}
			}
			document := &mavenrepo.SettingsDocument{Offline: &test.offline, Routing: mavenrepo.Settings{
				Mirrors: []mavenrepo.Mirror{{ID: "private", URL: "http://mirror.invalid", MirrorOf: "*"}},
				Servers: []mavenrepo.Server{{ID: "private", Username: "task", Password: "fixture-secret"}},
			}, Proxies: []mavenrepo.Proxy{{ID: "proxy", Host: "127.0.0.1", Port: proxy.Listener.Addr().(*net.TCPAddr).Port}}}
			session, err := Prepare(context.Background(), Config{Resolve: maven.ResolveOptions{Settings: document, Repository: maven.Repository{LocalRepository: &mavenrepo.LocalRepository{FS: local}}}})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			result, err := maven.Resolve(context.Background(), fstest.MapFS{"pom.xml": {Data: []byte(strings.ReplaceAll(sourcePOM, "${selected}", "1-SNAPSHOT"))}}, session.Options)
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != test.status || test.offline && calls != 0 || !test.offline && calls == 0 {
				t.Fatalf("status=%s calls=%d diagnostics=%+v", result.Status, calls, result.AllDiagnostics())
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(encoded), "fixture-secret") {
				t.Fatal("credential published")
			}
			var restored inventory.Result
			if err := json.Unmarshal(encoded, &restored); err != nil {
				t.Fatal(err)
			}
			view, err := restored.ForScope(inventory.Scope{ExcludeDev: true})
			if err != nil {
				t.Fatal(err)
			}
			candidates := inventory.ForMatching(view.Document).Components
			if view.Status != test.status || len(candidates) != 2 {
				t.Fatalf("audit status=%s candidates=%+v", view.Status, candidates)
			}
			for _, c := range candidates {
				if c.Name == "library" && c.Version != "1-SNAPSHOT" {
					t.Fatal("snapshot base identity changed")
				}
			}
		})
	}
}
