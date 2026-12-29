package main

import (
	"context"
	"crypto/sha256"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/scago/inventory"
)

// TestPublicRepository is deliberately opt-in: daily regression uses controlled
// HTTP repositories. These are unmodified, published project POMs, not synthetic
// roots. No Maven installation, local repository or host settings are involved.
func TestPublicRepository(t *testing.T) {
	if os.Getenv("SCAGO_PUBLIC_MAVEN_TEST") != "1" {
		t.Skip("set SCAGO_PUBLIC_MAVEN_TEST=1 for online Maven Central acceptance")
	}
	repository := os.Getenv("SCAGO_PUBLIC_MAVEN_REPO")
	if repository == "" {
		repository = centralURL
	}
	for _, project := range []struct {
		name, resource, dependency, version string
	}{
		{"junit-4.13.2", "junit/junit/4.13.2/junit-4.13.2.pom", "hamcrest-core", "1.3"},
		{"commons-lang3-3.14.0", "org/apache/commons/commons-lang3/3.14.0/commons-lang3-3.14.0.pom", "junit-jupiter-api", "5.10.0"},
		{"guava-33.2.1-jre", "com/google/guava/guava/33.2.1-jre/guava-33.2.1-jre.pom", "failureaccess", "1.0.2"},
	} {
		t.Run(project.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(repository, "/")+"/"+project.resource, nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			data, readErr := io.ReadAll(io.LimitReader(response.Body, maxInputBytes+1))
			closeErr := response.Body.Close()
			if response.StatusCode != http.StatusOK || readErr != nil || closeErr != nil || len(data) > maxInputBytes {
				t.Fatalf("project POM: HTTP %d read=%v close=%v", response.StatusCode, readErr, closeErr)
			}
			t.Logf("published POM SHA256=%x", sha256.Sum256(data))
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "pom.xml"), data, 0600); err != nil {
				t.Fatal(err)
			}
			environment := filepath.Join(root, "environment.json")
			if err := os.WriteFile(environment, []byte(`{"jdk":"17","os":{"name":"Linux","arch":"amd64"}}`), 0600); err != nil {
				t.Fatal(err)
			}
			result, code, stderr := runRemoteCLI(t, root, repository, "-"+inventory.FlagMavenEnvironment, environment, "-timeout", "3m")
			t.Logf("exit=%d status=%s components=%d nodes=%d relations=%d diagnostics=%d", code, result.Status, len(result.Document.Components), len(result.Document.Nodes), len(result.Document.Relations), len(result.AllDiagnostics()))
			if project.name == "commons-lang3-3.14.0" {
				// Dependency descriptor extensions do not execute in a consumer's
				// build. Keep their identity/source notices without a coverage gap.
				if code != exitComplete || result.Status != inventory.StatusComplete {
					t.Fatalf("dependency build configuration affected coverage: exit=%d %s", code, stderr)
				}
				gaps := map[string]bool{}
				for _, d := range result.AllDiagnostics() {
					if d.CoverageImpact != inventory.CoverageNone {
						t.Fatalf("unexpected coverage gap: %+v", d)
					}
					if d.Code == "mvn_extension_not_executed" {
						if len(d.Evidence) == 0 {
							t.Fatalf("extension evidence missing: %+v", d)
						}
						gaps[d.POM] = true
					}
				}
				for _, name := range []string{"org.easymock:easymock-parent:5.2.0", "org.openjdk.jmh:jmh-core:1.37", "org.objenesis:objenesis-parent:3.3", "net.sf.jopt-simple:jopt-simple:5.0.4"} {
					if !gaps[name] {
						t.Fatalf("missing extension boundary %s: %v", name, gaps)
					}
				}
				production, err := result.ForScope(inventory.Scope{ExcludeDev: true})
				var purls []string
				for _, c := range production.Document.Components {
					purls = append(purls, c.PURL)
				}
				sort.Strings(purls)
				if err != nil || production.Status != inventory.StatusComplete || !reflect.DeepEqual(purls, []string{"pkg:maven/org.apache.commons/commons-lang3@3.13.0", "pkg:maven/org.apache.commons/commons-text@1.11.0"}) {
					t.Fatalf("production scope: status=%s error=%v components=%+v", production.Status, err, production.Document.Components)
				}
				t.Logf("full closure and production scope complete; dependency extension notices retain source evidence")
			} else if project.name == "guava-33.2.1-jre" {
				if code != exitComplete || result.Status != inventory.StatusComplete {
					t.Fatalf("verified bundle semantics unresolved: exit=%d %s", code, stderr)
				}
				modelled := 0
				for _, d := range result.AllDiagnostics() {
					if d.Incomplete() {
						t.Fatalf("unexpected coverage gap: %+v", d)
					}
					if d.Code == "mvn_extension_modelled" {
						modelled++
						assertBundleProof(t, d)
					}
				}
				if modelled != 1 {
					t.Fatalf("verified root extension count=%d", modelled)
				}
			} else if code != exitComplete {
				t.Fatalf("public analysis incomplete: %s", stderr)
			}
			found := false
			var actual []string
			for _, component := range result.Document.Components {
				actual = append(actual, component.PURL)
				t.Logf("component=%s", component.PURL)
				if component.Name == project.dependency && component.Version == project.version {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected %s@%s missing", project.dependency, project.version)
			}
			var expected []string
			switch project.name {
			case "junit-4.13.2":
				expected = []string{"pkg:maven/org.hamcrest/hamcrest-core@1.3", "pkg:maven/org.hamcrest/hamcrest-library@1.3"}
			case "guava-33.2.1-jre":
				expected = []string{"pkg:maven/com.google.guava/failureaccess@1.0.2", "pkg:maven/com.google.guava/listenablefuture@9999.0-empty-to-avoid-conflict-with-guava", "pkg:maven/com.google.code.findbugs/jsr305@3.0.2", "pkg:maven/org.checkerframework/checker-qual@3.42.0", "pkg:maven/com.google.errorprone/error_prone_annotations@2.26.1", "pkg:maven/com.google.j2objc/j2objc-annotations@3.0.0"}
			}
			if expected != nil {
				sort.Strings(actual)
				sort.Strings(expected)
				if !reflect.DeepEqual(actual, expected) {
					t.Fatalf("closure mismatch: %v", actual)
				}
			}
		})
	}
}
