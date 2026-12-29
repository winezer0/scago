package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func dep(name, version, extra string) string {
	return `<dependency><groupId>g</groupId><artifactId>` + name + `</artifactId><version>` + version + `</version>` + extra + `</dependency>`
}

func TestRemoteConfigurationPreservesTaskCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, cleanup, err := bindRemoteFlags(flag.NewFlagSet("test", flag.ContinueOnError)).options(ctx)
	if !errors.Is(err, context.Canceled) || cleanup != nil {
		t.Fatalf("configuration cancellation=%v", err)
	}
}

func pom(name, version, extra string) string {
	return `<project><modelVersion>4.0.0</modelVersion><groupId>g</groupId><artifactId>` + name + `</artifactId><version>` + version + `</version>` + extra + `</project>`
}

func runRemoteCLI(t *testing.T, root, repo string, extra ...string) (inventory.Result, int, string) {
	t.Helper()
	args := append([]string{"-path", root, "-repo", repo, "-format", inventory.FormatResultJSON}, extra...)
	var output, stderr bytes.Buffer
	code := execute(context.Background(), args, &output, &stderr)
	var result inventory.Result
	if output.Len() > 0 {
		if err := json.Unmarshal(output.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
	}
	return result, code, stderr.String()
}

func TestRemoteCLIParentBOMMediationAndScope(t *testing.T) {
	root := t.TempDir()
	models := map[string]string{
		"/g/parent/1/parent-1.pom": pom("parent", "1", `<dependencyManagement><dependencies>`+dep("bom", "1", `<type>pom</type><scope>import</scope>`)+`</dependencies></dependencyManagement>`),
		"/g/bom/1/bom-1.pom":       pom("bom", "1", `<dependencyManagement><dependencies>`+dep("leaf", "3", "")+`</dependencies></dependencyManagement>`),
		"/g/left/1/left-1.pom":     pom("left", "1", `<dependencies>`+dep("leaf", "1", "")+dep("optional", "1", `<optional>true</optional>`)+`</dependencies>`),
		"/g/right/1/right-1.pom":   pom("right", "1", `<dependencies>`+dep("leaf", "2", "")+`</dependencies>`),
		"/g/leaf/3/leaf-3.pom":     pom("leaf", "3", ""),
		"/g/test/1/test-1.pom":     pom("test", "1", `<dependencies>`+dep("leaf", "1", "")+`</dependencies>`),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := models[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, body)
	}))
	defer server.Close()
	input := `<project><modelVersion>4.0.0</modelVersion><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><artifactId>app</artifactId><dependencies>` + dep("left", "1", "") + dep("right", "1", "") + dep("test", "1", `<scope>test</scope>`) + `</dependencies></project>`
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	result, code, stderr := runRemoteCLI(t, root, server.URL)
	if code != exitComplete || result.Status != inventory.StatusComplete {
		t.Fatalf("code=%d stderr=%s diagnostics=%+v", code, stderr, result.AllDiagnostics())
	}
	got := map[string]string{}
	for _, c := range result.Document.Components {
		got[c.Name] = c.Version
	}
	if len(got) != 4 || got["leaf"] != "3" || got["left"] != "1" || got["right"] != "1" || got["test"] != "1" {
		t.Fatalf("components=%v", got)
	}
	var leaf string
	for _, n := range result.Document.Nodes {
		for _, c := range result.Document.Components {
			if n.ComponentID == c.ID && c.Name == "leaf" {
				leaf = n.ID
			}
		}
	}
	count := 0
	for _, edge := range result.Document.Relations {
		if edge.To == leaf {
			count++
		}
	}
	if count != 3 {
		t.Fatalf("shared leaf incoming edges=%d", count)
	}
	if len(result.Document.Declarations) != 1 || result.Document.Declarations[0].Reason != inventory.ReasonExternalOptional {
		t.Fatalf("omitted=%+v", result.Document.Declarations)
	}
	production, err := result.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil || len(production.Document.Components) != 3 {
		t.Fatal("development filtering lost shared production dependencies")
	}
	cliProduction, code, stderr := runRemoteCLI(t, root, server.URL, "-exclude-dev")
	if code != exitComplete || cliProduction.Scope == nil || !cliProduction.Scope.ExcludeDev || len(cliProduction.Document.Components) != 3 {
		t.Fatalf("CLI scope=%+v code=%d stderr=%s", cliProduction.Scope, code, stderr)
	}
}

func TestRemoteCLIValidatesConfiguration(t *testing.T) {
	options, cleanup, err := bindRemoteFlags(flag.NewFlagSet("test", flag.ContinueOnError)).options(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	routing := options.Settings.BindRouting(options.Repository.Settings, nil)
	if options.Repository.Local != nil || options.Repository.LocalRepository != nil || options.Repository.Offline || len(routing.Repositories) != 1 || routing.Repositories[0].URL != centralURL || options.Settings.DiscoverHost {
		t.Fatal("CLI did not assemble remote-only default Central routing")
	}
	for _, args := range [][]string{
		{"-timeout", "0s"}, {"-request-timeout", "-1s"}, {"-repo", "file:///tmp/repository"}, {"-repo", "https://user:secret@example.org/"},
	} {
		var out, stderr bytes.Buffer
		if code := execute(context.Background(), append([]string{"-path", "unused"}, args...), &out, &stderr); code != exitFailure || out.Len() != 0 {
			t.Fatalf("code=%d stderr=%s", code, &stderr)
		}
	}
	for _, data := range []string{`{"jdk":"17","unknown":true}`, `{} {}`, `[]`, `null`, strings.Repeat(" ", maxEnvironmentBytes+1)} {
		filename := filepath.Join(t.TempDir(), "environment.json")
		if err := os.WriteFile(filename, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readEnvironment(filename); err == nil {
			t.Fatalf("accepted invalid environment %.80s", data)
		}
	}
}

func TestRemoteCLINeverReadsLocalMavenRepository(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	local := filepath.Join(home, ".m2", "repository", "g", "library", "2")
	if err := os.MkdirAll(local, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, "library-2.pom"), []byte(pom("library", "2", `<dependencies>`+dep("local-only", "1", "")+`</dependencies>`)), 0600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(key, home)
	}
	t.Setenv("M2_REPO", filepath.Join(home, ".m2", "repository"))
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(dependencyPOM), 0600); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); http.NotFound(w, r) }))
	defer server.Close()
	result, code, stderr := runRemoteCLI(t, root, server.URL)
	if code != exitPartial || len(result.Document.Components) != 1 || result.Document.Components[0].Name != "library" || requests.Load() == 0 {
		t.Fatalf("local repository affected resolution: exit=%d stderr=%s requests=%d", code, stderr, requests.Load())
	}
}

func TestRemoteCLIResourceTimeoutRetainsKnownComponent(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(dependencyPOM), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	result, code, stderr := runRemoteCLI(t, root, server.URL, "-request-timeout", "50ms")
	if code != exitPartial || len(result.Document.Components) != 1 || result.Document.Components[0].Version != "2" || len(result.AllDiagnostics()) == 0 {
		t.Fatalf("timeout lost facts: code=%d stderr=%s result=%+v", code, stderr, result)
	}
}

func TestRemoteCLIRangeCatalogAndRepositoryRecovery(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(pom("app", "1", `<dependencies>`+dep("library", "[1,3)", "")+`</dependencies>`)), 0600); err != nil {
		t.Fatal(err)
	}
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `<invalid/>`) }))
	defer broken.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/g/library/maven-metadata.xml":
			fmt.Fprint(w, `<metadata><groupId>g</groupId><artifactId>library</artifactId><versioning><versions><version>1</version><version>2</version><version>3</version></versions></versioning></metadata>`)
		case "/g/library/2/library-2.pom":
			fmt.Fprint(w, pom("library", "2", ""))
		default:
			http.NotFound(w, r)
		}
	}))
	defer good.Close()
	result, code, stderr := runRemoteCLI(t, root, broken.URL, "-repo", good.URL)
	if code != exitComplete || len(result.Document.Components) != 1 || result.Document.Components[0].Version != "2" || len(result.AllDiagnostics()) != 0 {
		t.Fatalf("code=%d stderr=%s result=%+v", code, stderr, result)
	}
	if len(result.Document.Decisions) != 1 {
		t.Fatalf("range decision lost: %+v", result.Document.Decisions)
	}
}

func TestRemoteCLIModuleIsolation(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"pom.xml":   pom("parent", "1", `<packaging>pom</packaging><modules><module>a</module><module>b</module></modules>`),
		"a/pom.xml": `<project><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>a</artifactId><dependencies>` + dep("leaf", "1", "") + `</dependencies></project>`,
		"b/pom.xml": `<project><parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>b</artifactId><dependencies>` + dep("leaf", "2", "") + `</dependencies></project>`,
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
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, version := range []string{"1", "2"} {
			if r.URL.Path == "/g/leaf/"+version+"/leaf-"+version+".pom" {
				fmt.Fprint(w, pom("leaf", version, ""))
				return
			}
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	result, code, stderr := runRemoteCLI(t, root, server.URL)
	if code != exitComplete || len(result.Document.ProjectComponents) != 3 || len(result.Document.Components) != 2 || len(result.Document.Relations) != 2 {
		t.Fatalf("code=%d stderr=%s result=%+v", code, stderr, result)
	}
	versions := map[string]bool{}
	for _, c := range result.Document.Components {
		versions[c.Version] = true
	}
	if !versions["1"] || !versions["2"] {
		t.Fatalf("module winners leaked: %v", versions)
	}
}

func TestRemoteCLIExplicitOSProfile(t *testing.T) {
	root := t.TempDir()
	input := pom("app", "1", `<profiles><profile><id>linux</id><activation><os><name>Linux</name></os></activation><dependencies>`+dep("native", "1", "")+`</dependencies></profile></profiles>`)
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, pom("native", "1", "")) }))
	defer server.Close()
	for _, target := range []struct {
		name  string
		count int
	}{{"Linux", 1}, {"Windows", 0}} {
		t.Run(target.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "env.json")
			if err := os.WriteFile(filename, []byte(`{"jdk":"17","os":{"name":"`+target.name+`"}}`), 0600); err != nil {
				t.Fatal(err)
			}
			result, code, stderr := runRemoteCLI(t, root, server.URL, "-"+inventory.FlagMavenEnvironment, filename)
			if (code != exitComplete && code != exitEmpty) || len(result.Document.Components) != target.count {
				t.Fatalf("code=%d stderr=%s components=%+v", code, stderr, result.Document.Components)
			}
		})
	}
}
