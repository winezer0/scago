package maven

import (
	"context"
	"io"
	"io/fs"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func TestLocalCallbackFallsBackToExplicitRepository(t *testing.T) {
	local := &mavenrepo.LocalRepository{FS: fstest.MapFS{"fixture/library/1/library-1.pom": &fstest.MapFile{Data: []byte(fixtureProject("library", "1", fixtureDependencies(fixtureDependency("leaf", "2", ""))))}, "fixture/leaf/2/leaf-2.pom": &fstest.MapFile{Data: []byte(fixtureProject("leaf", "2", ""))}}}
	for _, test := range []struct{ name, callback string }{
		{"missing", ""}, {"malformed", `<invalid/>`}, {"wrong identity", fixtureProject("different", "1", "")},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", ""))))}}, ResolveOptions{Repository: Repository{Offline: true, LocalRepository: local, Local: func(context.Context, Artifact) ([]byte, error) {
				if test.callback == "" {
					return nil, fs.ErrNotExist
				}
				return []byte(test.callback), nil
			}, Fetch: func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
				t.Fatal("offline fallback used network")
				return nil, fs.ErrPermission
			}}})
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != inventory.StatusComplete || len(result.Document.Components) != 2 || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"2"}) {
				t.Fatalf("status=%s diagnostics=%+v", result.Status, result.Document.Diagnostics)
			}
		})
	}
}

func TestLocalTimestampedSnapshotUsesMetadataAndKeepsBaseVersion(t *testing.T) {
	metadata := `<metadata><groupId>fixture</groupId><artifactId>library</artifactId><version>1-SNAPSHOT</version><versioning><snapshotVersions><snapshotVersion><extension>pom</extension><value>1-20261229.010203-2</value><updated>20261229010203</updated></snapshotVersion></snapshotVersions></versioning></metadata>`
	local := &mavenrepo.LocalRepository{FS: fstest.MapFS{
		"fixture/library/1-SNAPSHOT/maven-metadata-central.xml":      &fstest.MapFile{Data: []byte(metadata)},
		"fixture/library/1-SNAPSHOT/library-1-20261229.010203-2.pom": &fstest.MapFile{Data: []byte(fixtureProject("library", "1-SNAPSHOT", fixtureDependencies(fixtureDependency("leaf", "2", ""))))},
		"fixture/leaf/2/leaf-2.pom":                                  &fstest.MapFile{Data: []byte(fixtureProject("leaf", "2", ""))},
	}}
	result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1-SNAPSHOT", ""))))}}, ResolveOptions{Repository: Repository{Offline: true, LocalRepository: local}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusComplete || !reflect.DeepEqual(resolvedVersions(result.Document, "library"), []string{"1-SNAPSHOT"}) || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"2"}) {
		t.Fatalf("status=%s components=%+v diagnostics=%+v", result.Status, result.Document.Components, result.Document.Diagnostics)
	}
}

func TestLocalSnapshotMetadataDoesNotInventMissingComponents(t *testing.T) {
	local := &mavenrepo.LocalRepository{FS: fstest.MapFS{"fixture/library/1-SNAPSHOT/maven-metadata-local.xml": &fstest.MapFile{Data: []byte(`<metadata><groupId>other</groupId><artifactId>library</artifactId><version>1-SNAPSHOT</version><versioning><snapshot><timestamp>20261229.010203</timestamp><buildNumber>2</buildNumber></snapshot></versioning></metadata>`)}}}
	result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1-SNAPSHOT", ""))))}}, ResolveOptions{Repository: Repository{Offline: true, LocalRepository: local}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusPartial || len(result.Document.Components) != 1 || result.Document.Components[0].Version != "1-SNAPSHOT" {
		t.Fatal("invalid local metadata discarded declaration or fabricated a complete graph")
	}
}

func TestLocalResourcesShareMetadataLimitsAndKeepKnownCandidates(t *testing.T) {
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
	library := fixtureProject("library", "1", fixtureDependencies(fixtureDependency("leaf", "2", "")))
	leaf := fixtureProject("leaf", "2", "")
	total := int64(len(root) + len(library) + len(leaf))
	for _, test := range []struct {
		name   string
		limits inventory.MavenMetadataLimits
		gap    string
	}{
		{"exact boundary", inventory.MavenMetadataLimits{MaxReadBytes: total, MaxRetainedBytes: total}, ""},
		{"read boundary", inventory.MavenMetadataLimits{MaxReadBytes: int64(len(root) + len(library))}, diagnosticMetadataReadLimit},
		{"retention boundary", inventory.MavenMetadataLimits{MaxRetainedBytes: int64(len(root) + len(library))}, diagnosticMetadataRetentionLimit},
	} {
		t.Run(test.name, func(t *testing.T) {
			local := &mavenrepo.LocalRepository{FS: fstest.MapFS{"fixture/library/1/library-1.pom": {Data: []byte(library)}, "fixture/leaf/2/leaf-2.pom": {Data: []byte(leaf)}}}
			result, err := Resolve(context.Background(), fstest.MapFS{"pom.xml": {Data: []byte(root)}}, ResolveOptions{MetadataLimits: test.limits, Repository: Repository{Offline: true, LocalRepository: local}})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(resolvedVersions(result.Document, "library"), []string{"1"}) || !reflect.DeepEqual(resolvedVersions(result.Document, "leaf"), []string{"2"}) {
				t.Fatal("local limit dropped a known candidate")
			}
			if test.gap == "" && result.Status != inventory.StatusComplete || test.gap != "" && (result.Status != inventory.StatusPartial || !hasMetadataGap(result, test.gap)) {
				t.Fatalf("status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
			}
		})
	}
}
