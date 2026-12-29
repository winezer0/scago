package maven_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenrepo"
)

func TestSDKWorkspacePartialEntriesAndScopeOwnership(t *testing.T) {
	const dependency = `<dependencies><dependency><groupId>g</groupId><artifactId>old</artifactId><version>1</version></dependency></dependencies>`
	server := sdkRepository(t, map[string]string{
		"old/1":     `<distributionManagement><relocation><artifactId>current</artifactId></relocation></distributionManagement>`,
		"current/1": `<dependencies><dependency><groupId>g</groupId><artifactId>leaf</artifactId><version>1</version></dependency></dependencies>`,
		"leaf/1":    "",
	})
	files := fstest.MapFS{
		"pom.xml":             &fstest.MapFile{Data: []byte(sdkPOM("app", "1", `<modules><module>child</module><module>missing</module></modules>`))},
		"child/pom.xml":       &fstest.MapFile{Data: []byte(sdkPOM("child", "1", dependency))},
		"independent/pom.xml": &fstest.MapFile{Data: []byte(sdkPOM("independent", "1", dependency))},
	}
	result, err := maven.Resolve(context.Background(), files, maven.ResolveOptions{
		Workspace: true, Environment: inventory.MavenEnvironment{JDK: "17"},
		Repository: maven.Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "public", URL: server.URL}}}, Fetch: mavenrepo.HTTPFetcher(server.Client())},
	})
	if err != nil || result.Status != inventory.StatusPartial || result.Document.Analysis == nil {
		t.Fatalf("workspace error=%v result=%+v", err, result)
	}
	entries := map[string]string{}
	for _, entry := range result.Document.Analysis.Projects {
		entries[entry.Entry] = entry.Status
	}
	if len(entries) != 2 || entries["pom.xml"] != inventory.StatusPartial || entries["independent/pom.xml"] != inventory.StatusComplete {
		t.Fatalf("entry failures contaminated independent entry: %+v", entries)
	}
	before := sdkEncodeResult(t, result)
	var read inventory.Result
	if err := json.Unmarshal(before, &read); err != nil {
		t.Fatal(err)
	}
	scoped, err := read.ForScope(inventory.Scope{DirectOnly: true})
	if err != nil || scoped.Status != inventory.StatusPartial || scoped.Scope == nil || !scoped.Scope.DirectOnly {
		t.Fatalf("missing module disappeared from scope: error=%v scoped=%+v", err, scoped)
	}
	for _, component := range scoped.Document.Components {
		if component.Name == "leaf" {
			t.Fatal("transitive component retained in direct scope")
		}
	}
	if len(scoped.Document.Components) != 1 || len(inventory.DeclarationResolutions(scoped.Document)) != 2 {
		t.Fatalf("shared package lost its independent entry decisions: %+v", scoped.Document)
	}
	assertSDKOutcome(t, scoped.Document, "pkg:maven/g/current@1", "1", "1")
	for _, value := range inventory.DeclarationResolutions(scoped.Document) {
		if value.Conflict {
			t.Fatalf("scope broke package decision links: %+v", value)
		}
	}
	if !bytes.Equal(before, sdkEncodeResult(t, read)) {
		t.Fatal("scope mutated the retained full result")
	}
	// Mutation of the returned view must not affect the retained result or a
	// separate result decoded from the same bytes.
	scoped.Document.Analysis.Inputs[0].Path = "changed"
	scoped.Document.Components[0].Declarations[0].SubjectPURL = "pkg:maven/g/changed@9"
	if !bytes.Equal(before, sdkEncodeResult(t, read)) || !bytes.Equal(before, sdkEncodeResult(t, result)) {
		t.Fatal("returned view shares mutable result ownership")
	}
}

func TestSDKCancellationStopsRepositoryAndDoesNotPoisonNextCall(t *testing.T) {
	started, release := make(chan struct{}, 1), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-req.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	files := fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(sdkPOM("app", "1", `<dependencies><dependency><groupId>g</groupId><artifactId>old</artifactId><version>1</version></dependency></dependencies>`))}}
	options := maven.ResolveOptions{Environment: inventory.MavenEnvironment{JDK: "17"},
		Repository: maven.Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "public", URL: server.URL}}}, Fetch: mavenrepo.HTTPFetcher(server.Client())}}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	type outcome struct {
		result inventory.Result
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := maven.Resolve(ctx, files, options)
		done <- outcome{result, err}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("repository request did not start")
	}
	cancel()
	select {
	case value := <-done:
		if !errors.Is(value.err, context.Canceled) || len(value.result.Document.Components) != 0 {
			t.Fatalf("cancelled call published a result: %+v", value)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("repository cancellation did not stop Resolve")
	}
	working := sdkRepository(t, map[string]string{"old/1": ""})
	options.Repository.Settings.Repositories[0].URL = working.URL
	options.Repository.Fetch = mavenrepo.HTTPFetcher(working.Client())
	result, err := maven.Resolve(context.Background(), files, options)
	if err != nil || result.Status != inventory.StatusComplete || len(result.Document.Components) != 1 {
		t.Fatalf("later independent call inherited cancellation: error=%v result=%+v", err, result)
	}
}

func sdkEncodeResult(t *testing.T, result inventory.Result) []byte {
	t.Helper()
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
