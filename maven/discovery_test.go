package maven

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func TestDiscoverWorkspaceRetainsInactiveModuleOwnership(t *testing.T) {
	files := fstest.MapFS{
		"pom.xml":             {Data: []byte(`<project><groupId>test</groupId><artifactId>root</artifactId><version>1</version><packaging>pom</packaging><profiles><profile><id>optional</id><activation><property><name>enable</name></property></activation><modules><module>child</module></modules></profile></profiles></project>`)},
		"child/pom.xml":       {Data: []byte(`<project><groupId>test</groupId><artifactId>child</artifactId><version>1</version></project>`)},
		"independent/pom.xml": {Data: []byte(`<project><groupId>test</groupId><artifactId>other</artifactId><version>1</version></project>`)},
	}
	discovery, err := DiscoverWorkspace(context.Background(), files, ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !discovery.Complete || !reflect.DeepEqual(discovery.Entries, []string{"independent/pom.xml", "pom.xml"}) {
		t.Fatalf("discovery=%+v", discovery)
	}
	for _, input := range discovery.Inputs {
		if input.Path == "child/pom.xml" && (input.Role == inventory.InputEntry || !reflect.DeepEqual(input.Owners, []string{"pom.xml"})) {
			t.Fatalf("inactive module became entry: %+v", input)
		}
	}
	resolved, err := Resolve(context.Background(), files, ResolveOptions{Workspace: true})
	if err != nil || len(resolved.Document.Analysis.Projects) != 2 {
		t.Fatalf("static resolution diverged: %v %+v", err, resolved.Document.Analysis)
	}
}

func TestDiscoverWorkspaceRejectsInvalidInputs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DiscoverWorkspace(ctx, fstest.MapFS{}, ResolveOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := DiscoverWorkspace(context.Background(), nil, ResolveOptions{}); err == nil {
		t.Fatal("nil source accepted")
	}
	if _, err := DiscoverWorkspace(context.Background(), fstest.MapFS{}, ResolveOptions{Options: Options{Path: "pom.xml"}}); err == nil {
		t.Fatal("non-workspace path accepted")
	}
}
