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
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenconfig"
)

func TestCLISettingsAndSDKShareConfiguration(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(pom("app", "1", `<dependencies>`+dep("library", "${selected}", "")+`</dependencies>`)), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/wrong/") {
			http.Error(w, "layout-ineligible mirror selected", http.StatusBadRequest)
			return
		}
		user, password, ok := r.BasicAuth()
		if !ok || user != "user" || password != "task-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, pom("library", "2", ""))
	}))
	defer server.Close()
	settings := filepath.Join(t.TempDir(), "settings.xml")
	if err := os.WriteFile(settings, []byte(`<settings><mirrors><mirror><id>legacy-only</id><url>`+server.URL+`/wrong</url><mirrorOf>central</mirrorOf><mirrorOfLayouts>legacy</mirrorOfLayouts></mirror><mirror><id>private</id><url>`+server.URL+`</url><mirrorOf>*</mirrorOf></mirror></mirrors><servers><server><id>private</id><username>user</username><password>task-secret</password></server></servers><profiles><profile><id>task</id><activation><activeByDefault>true</activeByDefault></activation><properties><selected>2</selected></properties></profile></profiles></settings>`), 0600); err != nil {
		t.Fatal(err)
	}
	var output, stderr bytes.Buffer
	code := execute(context.Background(), []string{"-path", root, "-maven-settings", settings, "-format", inventory.FormatResultJSON}, &output, &stderr)
	if code != exitComplete {
		t.Fatalf("code=%d stderr=%s", code, &stderr)
	}
	var cli inventory.Result
	if err := json.Unmarshal(output.Bytes(), &cli); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String()+stderr.String(), "task-secret") {
		t.Fatal("CLI disclosed settings credentials")
	}
	session, err := mavenconfig.Prepare(context.Background(), mavenconfig.Config{UserSettings: settings, Resolve: maven.ResolveOptions{Options: maven.Options{Path: ".", MaxBytes: maven.DefaultMaxBytes}, Workspace: true}})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	input, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	sdk, err := maven.Resolve(context.Background(), input.FS(), session.Options)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(inventory.PackageEdges(cli.Document), inventory.PackageEdges(sdk.Document)) || len(cli.Document.Components) != 1 || cli.Document.Components[0].Version != "2" {
		t.Fatal("SDK/CLI diverged")
	}
	if cli.Document.Resolution.Maven.Configuration.Sources[0].SHA256 != sdk.Document.Resolution.Maven.Configuration.Sources[0].SHA256 {
		t.Fatal("configuration source provenance differs")
	}
	if !reflect.DeepEqual(cli.Document.Resolution.Maven.Repositories, sdk.Document.Resolution.Maven.Repositories) {
		t.Fatal("SDK/CLI lost mirror layout context")
	}
	found := false
	for _, repository := range cli.Document.Resolution.Maven.Repositories {
		if repository.ID == "legacy-only" {
			found = repository.Layout == "default" && repository.MirrorOfLayouts == "legacy"
		}
	}
	if !found {
		t.Fatal("saved CLI result lost mirror layout selection rules")
	}
}

func TestCLIExplicitLocalOffline(t *testing.T) {
	root, local := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(dependencyPOM), 0600); err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(local, "g", "library", "2")
	if err := os.MkdirAll(artifact, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artifact, "library-2.pom"), []byte(pom("library", "2", "")), 0600); err != nil {
		t.Fatal(err)
	}
	var output, stderr bytes.Buffer
	code := execute(context.Background(), []string{"-path", root, "-maven-local-repository", local, "-maven-offline", "-format", inventory.FormatResultJSON}, &output, &stderr)
	if code != exitComplete {
		t.Fatalf("code=%d stderr=%s", code, &stderr)
	}
	var result inventory.Result
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusComplete || !result.Document.Resolution.Maven.Offline || !result.Document.Resolution.Maven.HasLocalSource || result.Document.Resolution.Maven.Configuration.DiscoverHost {
		t.Fatal("offline local context incomplete")
	}
}
