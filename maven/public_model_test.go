package maven

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func TestPublishedModelCharsetAndExtensionComments(t *testing.T) {
	for _, test := range []struct {
		name, build string
		partial     bool
	}{
		{"comment", `<build><!-- <extensions><extension><artifactId>example</artifactId></extension></extensions> --></build>`, false},
		{"empty", `<build><extensions/></build>`, false},
		{"live extension", `<build><extensions><extension><groupId>g</groupId><artifactId>extension</artifactId><version>1</version></extension></extensions></build>`, true},
		{"inactive extension profile", `<profiles><profile><id>inactive</id><build><extensions><extension><artifactId>example</artifactId></extension></extensions></build></profile></profiles>`, false},
		{"active extension profile", `<profiles><profile><id>active</id><activation><activeByDefault>true</activeByDefault></activation><build><extensions><extension><artifactId>example</artifactId></extension></extensions></build></profile></profiles>`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := `<?xml version="1.0" encoding="ISO-8859-1"?>` + fixtureProject("app", "1", `<properties><label>caf`+string([]byte{0xe9})+`</label></properties>`+test.build)
			parsed, err := Parse(context.Background(), []byte(body), Options{})
			if err != nil || !strings.Contains(parsed.Properties.Content, "café") {
				t.Fatalf("Latin1 parse: %+v %v", parsed, err)
			}
			result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(body)}}, ResolveOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if (result.Status == inventory.StatusPartial) != test.partial {
				t.Fatalf("status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
			}
		})
	}
	if _, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(`<project/>`)}}, ResolveOptions{}); !errors.Is(err, ErrInvalidPOM) {
		t.Fatalf("empty project accepted: %v", err)
	}
}

func TestConditionalGraphDeclarationIDsStayLinked(t *testing.T) {
	root := fixtureProject("app", "1", `<properties><selected>1</selected></properties><profiles><profile><id>linux</id><activation><os><family>unix</family></os></activation><properties><selected>2</selected></properties></profile></profiles>`+fixtureDependencies(fixtureDependency("target", "${selected}", "")))
	result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(root)}}, ResolveOptions{Repository: Repository{Offline: true, Local: func(_ context.Context, a Artifact) ([]byte, error) {
		return []byte(fixtureProject(a.Name, a.Version, "")), nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(resolvedVersions(result.Document, "target"), []string{"1", "2"}) {
		t.Fatalf("conditional components=%+v", result.Document.Components)
	}
	for _, component := range result.Document.Components {
		for _, decl := range component.Declarations {
			if decl.ID != inventory.DeclarationID(component.ID, decl) || len(decl.Conditions) == 0 {
				t.Fatalf("stale declaration: %+v", decl)
			}
		}
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded inventory.Result
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
}

func TestRawScopeAndRemoteDeclarationSnapshot(t *testing.T) {
	result := resolveFixture(t, `<properties><selected.scope>test</selected.scope></properties>`+fixtureDependencies(fixtureDependency("library", "1", `<scope>${selected.scope}</scope>`)), map[string]string{"library:1": fixtureDependencies(fixtureDependency("leaf", "1", "")), "leaf:1": ""})
	for _, c := range result.Document.Components {
		for _, d := range c.Declarations {
			if c.Name == "library" && (d.DeclaredScope != "${selected.scope}" || d.EffectiveScope != scopeTest) {
				t.Fatalf("scope evidence=%+v", d)
			}
			if c.Name == "leaf" && (len(d.Evidence) != 1 || d.Evidence[0].InputSnapshot == "" || d.Evidence[0].Location.Snapshot != d.Evidence[0].InputSnapshot || d.Evidence[0].NodeID == "") {
				t.Fatalf("remote declaration evidence=%+v", d)
			}
		}
	}
}
