package maven

import (
	"archive/zip"
	"bytes"
	"github.com/winezer0/scago/inventory"
	"strings"
	"testing"
)

func wrapperTestArchive(t *testing.T, metadata []string) string {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, body := range metadata {
		entry, err := writer.Create("META-INF/maven/" + takariWrapperGroup + "/" + wrapperArtifact + "/pom.properties")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.String()
}

func TestWrapperArchiveIdentityAndBoundaries(t *testing.T) {
	const metadata = "groupId=io.takari\nartifactId=maven-wrapper\nversion=0.2.3"
	for _, test := range []struct {
		name, jar string
		want      int
		partial   bool
	}{
		{"provided artifact", wrapperTestArchive(t, []string{metadata}), 1, false},
		{"invalid archive", "not a ZIP", 0, true},
		{"oversized metadata", wrapperTestArchive(t, []string{strings.Repeat("v", wrapperMetadataLimit+1)}), 0, true},
		{"mismatched metadata", wrapperTestArchive(t, []string{strings.Replace(metadata, "io.takari", "other", 1)}), 0, true},
		{"conflicting versions", wrapperTestArchive(t, []string{metadata, strings.Replace(metadata, "0.2.3", "0.2.4", 1)}), 2, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := map[string]string{"pom.xml": fixtureProject("app", "1", ""), ".mvn/" + wrapperJar: test.jar, ".mvn/" + wrapperManifest: "wrapperUrl=" + wrapperFixtureURL}
			result := resolveComplex(t, files, nil, inventory.MavenEnvironment{JDK: "17"})
			if (result.Status == inventory.StatusPartial) != test.partial || len(inventory.ForMatching(result.Document).Components) != test.want {
				t.Fatalf("status=%s components=%+v diagnostics=%+v", result.Status, result.Document.Components, result.AllDiagnostics())
			}
			if !test.partial && result.Document.Components[0].PURL != "pkg:maven/io.takari/maven-wrapper@0.2.3" {
				t.Fatal("download declaration replaced supplied tool")
			}
			scoped, err := result.ForScope(inventory.Scope{ExcludeTools: true})
			if err != nil || scoped.Status != inventory.StatusComplete || len(scoped.Document.Components) != 0 {
				t.Fatalf("owned archive gap survived exclusion: %+v %v", scoped, err)
			}
		})
	}
}

func TestWrapperRespectsSharedGraphLimits(t *testing.T) {
	options := ResolveOptions{Limits: inventory.Limits{Nodes: 1}}
	result := resolveComplexOptions(t, map[string]string{"pom.xml": fixtureProject("app", "1", ""), ".mvn/" + wrapperManifest: "wrapperUrl=" + wrapperFixtureURL}, nil, options)
	if result.Status != inventory.StatusPartial || len(result.Document.Nodes) != 1 || result.Document.Nodes[0].Project == false {
		t.Fatal("tool bypassed graph limits or removed known project")
	}
}
