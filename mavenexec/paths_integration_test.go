package mavenexec

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

// Reuse the reviewed launcher's private offline plugin cache. Maven itself must
// prove the non-verbose scope promotion and verbose conflict-loser semantics.
func assertLauncherSharedPaths(t *testing.T, ctx context.Context, options Options, cache string) {
	t.Helper()
	pom := `<project><modelVersion>4.0.0</modelVersion><groupId>test</groupId><artifactId>root</artifactId><version>1</version><dependencies>` + integrationDependency("dev-parent", "1", "test") + integrationDependency("runtime-parent", "1", "compile") + `</dependencies></project>`
	sources := fstest.MapFS{"pom.xml": {Data: []byte(pom)}}
	for _, conflict := range []bool{false, true} {
		capture := t.TempDir()
		if output := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_OUTPUT"); output != "" {
			var err error
			capture, err = os.MkdirTemp(output, "shared-paths-")
			if err != nil {
				t.Fatal(err)
			}
		}
		options.Runner = &oracleCommandRunner{directory: capture}
		version := "1"
		if conflict {
			version = "2"
		}
		for _, artifact := range []struct{ name, version, dependencies string }{
			{"dev-parent", "1", integrationDependency("shared", "1", "compile")},
			{"runtime-parent", "1", integrationDependency("shared", version, "compile")},
			{"shared", "1", integrationDependency("leaf", "1", "compile")},
			{"shared", "2", integrationDependency("loser-leaf", "1", "compile")},
			{"leaf", "1", ""}, {"loser-leaf", "1", ""},
		} {
			prefix := filepath.Join(cache, "test", artifact.name, artifact.version, artifact.name+"-"+artifact.version)
			if err := os.MkdirAll(filepath.Dir(prefix), 0700); err != nil {
				t.Fatal(err)
			}
			body := `<project><modelVersion>4.0.0</modelVersion><groupId>test</groupId><artifactId>` + artifact.name + `</artifactId><version>` + artifact.version + `</version><dependencies>` + artifact.dependencies + `</dependencies></project>`
			if err := os.WriteFile(prefix+".pom", []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(prefix+".jar", []byte("PK\x05\x06"+strings.Repeat("\x00", 18)), 0600); err != nil {
				t.Fatal(err)
			}
		}
		result, err := Resolve(ctx, sources, options)
		if err != nil || result.Status != inventory.StatusComplete {
			t.Fatalf("conflict=%t status=%s error=%v diagnostics=%+v", conflict, result.Status, err, result.AllDiagnostics())
		}
		restored, _ := persistAuditResult(t, result)
		view, err := restored.ForScope(inventory.Scope{ExcludeDev: true})
		if err != nil {
			t.Fatal(err)
		}
		assertAuditCandidates(t, inventory.ForMatching(view.Document), []string{"runtime-parent", "shared", "leaf"})
		assertAuditExport(t, view, []string{"runtime-parent", "shared", "leaf"})
		if len(view.Document.Relations) != 3 || conflict && len(result.Document.Decisions) != 1 {
			t.Fatalf("conflict=%t runtime edges=%d decisions=%d evidence=%s", conflict, len(view.Document.Relations), len(result.Document.Decisions), capture)
		}
	}
}

func integrationDependency(name, version, scope string) string {
	return `<dependency><groupId>test</groupId><artifactId>` + name + `</artifactId><version>` + version + `</version><scope>` + scope + `</scope></dependency>`
}
