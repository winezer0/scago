package maven

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func fixtureDependency(name, version, extra string) string {
	value := ""
	if version != "" {
		value = "<version>" + version + "</version>"
	}
	return "<dependency><groupId>fixture</groupId><artifactId>" + name + "</artifactId>" + value + extra + "</dependency>"
}

func fixtureProject(name, version, body string) string {
	return "<project><modelVersion>4.0.0</modelVersion><groupId>fixture</groupId><artifactId>" + name + "</artifactId><version>" + version + "</version>" + body + "</project>"
}

func fixtureDependencies(body string) string { return "<dependencies>" + body + "</dependencies>" }
func fixtureManagement(body string) string {
	return "<dependencyManagement>" + fixtureDependencies(body) + "</dependencyManagement>"
}

func resolveFixture(t *testing.T, rootBody string, models map[string]string) inventory.Result {
	t.Helper()
	result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(fixtureProject("app", "1", rootBody))}}, ResolveOptions{
		Repository: Repository{Offline: true, Local: func(_ context.Context, artifact Artifact) ([]byte, error) {
			if value, ok := models[artifact.Name+":"+artifact.Version]; ok {
				return []byte(fixtureProject(artifact.Name, artifact.Version, value)), nil
			}
			return nil, fs.ErrNotExist
		}},
		Versions: func(context.Context, string, string) ([]string, error) { return []string{"1", "2", "3"}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := inventory.ValidateReferences(result.Document); err != nil {
		t.Fatal(err)
	}
	encoded, err := inventory.Marshal(result.Document)
	if err != nil {
		t.Fatal(err)
	}
	readBack, err := inventory.Unmarshal(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(inventory.PackageEdges(readBack), inventory.PackageEdges(result.Document)) {
		t.Fatal("graph changed after persistence")
	}
	return result
}

func resolvedEdges(document inventory.Document) []string {
	var values []string
	for _, edge := range inventory.PackageEdges(document) {
		values = append(values, edge.From+" -> "+edge.To)
	}
	sort.Strings(values)
	return values
}

func resolvedVersions(document inventory.Document, name string) []string {
	seen := map[string]bool{}
	for _, component := range document.Components {
		if component.Name == name {
			seen[component.Version] = true
		}
	}
	var values []string
	for value := range seen {
		values = append(values, value)
	}
	sort.Strings(values)
	return values
}

func TestResolveRecursiveGraphAndMissingDescriptor(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(map[bool]string{false: "complete chain", true: "missing terminal descriptor"}[missing], func(t *testing.T) {
			models := map[string]string{"a:1": fixtureDependencies(fixtureDependency("b", "2", "")), "b:2": ""}
			if missing {
				delete(models, "b:2")
			}
			result := resolveFixture(t, fixtureDependencies(fixtureDependency("a", "1", "")), models)
			want := []string{"pkg:maven/fixture/a@1 -> pkg:maven/fixture/b@2", "pkg:maven/fixture/app@1 -> pkg:maven/fixture/a@1"}
			if got := resolvedEdges(result.Document); !reflect.DeepEqual(got, want) {
				t.Fatalf("edges=%v want=%v", got, want)
			}
			if (result.Status == inventory.StatusPartial) != missing {
				t.Fatalf("status=%s diagnostics=%+v", result.Status, result.Document.Diagnostics)
			}
			for _, component := range result.Document.Components {
				if component.VersionSource != inventory.VersionSourceResolved {
					t.Fatalf("not selected: %+v", component)
				}
			}
			if missing {
				if len(result.Document.Diagnostics) != 1 || result.Document.Diagnostics[0].Code != inventory.MetadataNotFound || len(result.Document.Diagnostics[0].Occurrences) != 1 || result.Document.Diagnostics[0].Occurrences[0].NodeRef == "" {
					t.Fatalf("unattributed gap: %+v", result.Document.Diagnostics)
				}
			}
		})
	}
}

func TestResolveManagementBOMAndRawEvidence(t *testing.T) {
	for _, test := range []struct{ name, root, raw, want string }{
		{"root override", fixtureManagement(fixtureDependency("target", "3", "")) + fixtureDependencies(fixtureDependency("left", "1", "")), "2", "3"},
		{"managed versionless", fixtureManagement(fixtureDependency("target", "3", "")) + fixtureDependencies(fixtureDependency("target", "", "")), "", "3"},
		{"BOM", fixtureManagement(fixtureDependency("bom", "2", "<type>pom</type><scope>import</scope>")) + fixtureDependencies(fixtureDependency("target", "", "")), "", "2"},
		{"property", "<properties><target.version>2</target.version></properties>" + fixtureDependencies(fixtureDependency("target", "${target.version}", "")), "${target.version}", "2"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := resolveFixture(t, test.root, map[string]string{"left:1": fixtureDependencies(fixtureDependency("target", "2", "")), "target:2": "", "target:3": "", "bom:2": fixtureManagement(fixtureDependency("target", "2", ""))})
			if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "target"), []string{test.want}) {
				t.Fatalf("result=%+v", result)
			}
			found := false
			for _, component := range result.Document.Components {
				if component.Name == "target" {
					for _, declaration := range component.Declarations {
						found = found || declaration.Version == test.raw
					}
				}
			}
			if !found {
				t.Fatalf("raw declaration lost: %+v", result.Document.Components)
			}
			if test.raw != test.want && len(inventory.DeclarationResolutions(result.Document)) == 0 {
				t.Fatal("missing linked decision")
			}
		})
	}
}

func TestResolvePropertyCycleAndCancellation(t *testing.T) {
	result := resolveFixture(t, "<properties><a>${b}</a><b>${a}</b></properties>"+fixtureDependencies(fixtureDependency("target", "${a}", "")), nil)
	if result.Status != inventory.StatusPartial || !reflect.DeepEqual(resolvedVersions(result.Document, "target"), []string{""}) {
		t.Fatalf("cycle=%+v", result)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Resolve(ctx, fstest.MapFS{}, ResolveOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel=%v", err)
	}
	if _, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte("<project>")}}, ResolveOptions{}); err == nil {
		t.Fatal("invalid root accepted")
	}
	if _, err := Resolve(context.Background(), nil, ResolveOptions{}); err == nil {
		t.Fatal("nil snapshot accepted")
	}
	if _, err := Resolve(context.Background(), fstest.MapFS{}, ResolveOptions{Options: Options{Path: "../pom.xml"}}); err == nil {
		t.Fatal("path escape accepted")
	}
	if strings.Contains(result.Document.Components[0].Version, "${") {
		t.Fatal("unresolved expression became actual version")
	}
}
