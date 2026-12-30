package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/scago/inventory"
)

// These are additional immutable public-source cases, including honest partial
// controls. Daily tests remain independent of network access and old engines.
func TestPublicAdditionalProjects(t *testing.T) {
	root := os.Getenv("SCAGO_PUBLIC_MAVEN_SOURCES")
	if root == "" {
		t.Skip("set SCAGO_PUBLIC_MAVEN_SOURCES to the pinned checkout directory")
	}
	repository := os.Getenv("SCAGO_PUBLIC_MAVEN_REPO")
	if repository == "" {
		repository = centralURL
	}
	for _, project := range additionalPublicProjects() {
		t.Run(project.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
			defer cancel()
			checkout := filepath.Join(root, project.name)
			for _, check := range []struct {
				args []string
				want string
			}{
				{[]string{"rev-parse", "HEAD"}, project.commit},
				{[]string{"status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching"}, ""},
			} {
				data, err := exec.CommandContext(ctx, "git", append([]string{"-C", checkout}, check.args...)...).CombinedOutput()
				if err != nil || strings.TrimSpace(string(data)) != check.want {
					t.Fatalf("checkout verification: %v %s", err, data)
				}
			}
			temp := t.TempDir()
			environment, output := filepath.Join(temp, "environment.json"), filepath.Join(temp, "result.json")
			if err := os.WriteFile(environment, []byte(`{"jdk":"17","os":{"name":"Linux","arch":"amd64"}}`), 0600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			code := execute(ctx, []string{"-path", checkout, "-repo", repository, "-maven-environment", environment, "-format", inventory.FormatResultJSON, "-out", output, "-timeout", "8m"}, &stdout, &stderr)
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatalf("exit=%d stderr=%s read=%v", code, &stderr, err)
			}
			var result inventory.Result
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			wantExit := exitComplete
			if project.status == inventory.StatusPartial {
				wantExit = exitPartial
			}
			result = assertPublicToolScope(t, result, project.name, true)
			doc := result.Document
			if code != wantExit || stdout.Len() != 0 || result.Status != project.status || len(doc.Components) != project.components || len(doc.ProjectComponents) != project.projects || len(doc.Nodes) != project.nodes || len(doc.Relations) != project.relations {
				t.Fatalf("baseline changed: exit=%d status=%s components=%d projects=%d nodes=%d relations=%d stderr=%s", code, result.Status, len(doc.Components), len(doc.ProjectComponents), len(doc.Nodes), len(doc.Relations), &stderr)
			}
			if doc.Analysis == nil || !doc.Analysis.DiscoveryComplete || len(doc.Analysis.Projects) != 1 {
				t.Fatal("workspace discovery or independent entry lost")
			}
			entry := doc.Analysis.Projects[0]
			if entry.Entry != "pom.xml" || entry.Status != project.status || entry.SelectionComplete != (project.status == inventory.StatusComplete) || len(entry.Modules) != project.projects {
				t.Fatalf("entry completeness is dishonest: %+v", entry)
			}
			gaps := 0
			for _, issue := range result.AllDiagnostics() {
				if issue.Incomplete() {
					gaps++
					if issue.Code != "mvn_extension_not_executed" || !strings.Contains(issue.Message, "custom model behavior is unknown") {
						t.Fatalf("unexpected incomplete reason: %+v", issue)
					}
				}
			}
			if gaps != project.gaps {
				t.Fatalf("coverage diagnostics changed: %d want=%d", gaps, project.gaps)
			}
			assertSourceGraphContexts(t, doc)
			assertAdditionalPublicSemantics(t, project.name, checkout, result)
			t.Logf("commit=%s exit=%d status=%s components=%d nodes=%d relations=%d gaps=%d", project.commit, code, result.Status, len(doc.Components), len(doc.Nodes), len(doc.Relations), gaps)
		})
	}
}

func assertAdditionalPublicSemantics(t *testing.T, name, checkout string, result inventory.Result) {
	t.Helper()
	doc := result.Document
	scenarios := map[string]bool{}
	for _, node := range doc.Nodes {
		scenarios[node.Context["scenario"]] = true
	}
	wantScenarios := map[string]int{"gson": 16, "jackson-databind": 4, "commons-collections": 1, "netty-tcnative": 4, "spring-cloud-openfeign": 1}[name]
	if len(scenarios) != wantScenarios {
		t.Fatalf("conditional declaration hypotheses lost: %d want=%d", len(scenarios), wantScenarios)
	}
	assertAdditionalExtensionProofs(t, name, result)
	if name == "netty-tcnative" || name == "spring-cloud-openfeign" {
		assertNativeAndBOMProject(t, name, checkout, result)
		return
	}
	if name == "gson" {
		node := sourceNode(t, doc, "proto/pom.xml", "gson", "2.11.0")
		assertPublicReactorSource(t, node, checkout, "gson/pom.xml")
		if sourceNode(t, doc, "gson/pom.xml", "truth", "1.4.2").Context["maven_scope"] != "test" || sourceNode(t, doc, "metrics/pom.xml", "jackson-databind", "2.17.0").Context["maven_scope"] != "compile" {
			t.Fatal("inherited test management or independent module compile dependency lost")
		}
		sourceNode(t, doc, "proto/pom.xml", "protobuf-java", "4.26.1")
		return
	}
	if name == "jackson-databind" {
		for _, component := range doc.Components {
			if component.Name != "jackson-core" && component.Name != "jackson-annotations" {
				continue
			}
			for _, declaration := range component.Declarations {
				if component.Version != "2.17.2" || !strings.HasPrefix(declaration.Version, "${jackson.version.") || declaration.EffectiveScope != "compile" {
					t.Fatalf("parent/BOM property source lost: %+v %+v", component, declaration)
				}
			}
		}
		if sourceNode(t, doc, "pom.xml", "byte-buddy", "1.14.13").Context["maven_scope"] != "test" {
			t.Fatal("direct Byte Buddy must win the older Mockito transitive request")
		}
	}
	production, err := result.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil || production.Status != result.Status {
		t.Fatalf("scope erased a workspace coverage boundary: error=%v status=%s", err, production.Status)
	}
	want := 0
	if name == "jackson-databind" {
		want = 2
	}
	if len(production.Document.Components) != want {
		t.Fatalf("test dependencies leaked into production: %+v", production.Document.Components)
	}
	for _, component := range production.Document.Components {
		if component.Name != "jackson-core" && component.Name != "jackson-annotations" {
			t.Fatalf("unexpected runtime dependency: %s", component.PURL)
		}
	}
}

func assertAdditionalExtensionProofs(t *testing.T, name string, result inventory.Result) {
	t.Helper()
	// Independently captured published artifact digests, not values imported
	// from the production registry. Both resource proofs must survive JSON IO.
	type proof struct{ pom, jar, descriptor string }
	const plexus = "META-INF/plexus/components.xml"
	const sisu = "META-INF/sisu/javax.inject.Named"
	expected := map[string]proof{}
	if name == "gson" || name == "netty-tcnative" {
		expected["kr.motd.maven:os-maven-plugin:1.7.1"] = proof{"4b758004422b9633dd318f29e784f1d180bd8a5920cd50af1930861f6d6a5476", "f47aeef86821e52b2b18758978bd045f03d722292e32e747082122c6228952e0", plexus}
	}
	if name == "jackson-databind" {
		expected = map[string]proof{
			"org.apache.felix:maven-bundle-plugin:5.1.9":             {"5b85e06c7edaef3430c3dfd43e7ae165914a8a7b3cf94f61aa92b9a3f1307890", "d5379a3b8dd9b898c2953a1efea780cb5dc06029399ac492bbca13d65aa28eaf", plexus},
			"org.apache.maven.scm:maven-scm-manager-plexus:2.0.1":    {"96540f0fe3708c6a017fccc5a46343dd1ba092492c2c294689d5cf7b5fd02743", "ae8c53b300a42815d6ad12f8f3b80ca2066e9f0d949f658fc6148e6cc72bad06", sisu},
			"org.apache.maven.scm:maven-scm-provider-gitexe:2.0.1":   {"4c23df6b2cb737760745966e999284992e975dbe5944380b0d1bc397d4b1e8e6", "e6844028479820826db3c1bca6bbab3e02d0933526c65a707a1165a449ed03ac", sisu},
			"org.kathrynhuxtable.maven.wagon:wagon-gitsite:0.3.1":    {"8cb44adf479ed2fbd0601f4370e9507111b346905f0c86519666059e43683de0", "636047154b24670c92fbe89f846cd7130e25795961604f175a6e8dfc6157843e", plexus},
			"org.sonatype.plugins:nexus-staging-maven-plugin:1.6.13": {"262d31d3d988d1c417137da71356f59ef9d8a6479f679c036a406e61a4fa49f5", "308699bfb8ceda2b261113bbae36661a56c3b0c2b900828332e05f3cdee38de2", plexus},
		}
	}
	seen := map[string]bool{}
	for _, issue := range result.AllDiagnostics() {
		if issue.Code != "mvn_extension_modelled" && !issue.Incomplete() {
			continue
		}
		if len(issue.Evidence) != 3 {
			t.Fatalf("missing extension declaration/POM/JAR proof: %+v", issue)
		}
		pom, jar := issue.Evidence[1], issue.Evidence[2]
		want, ok := expected[pom.Location.Path]
		if !ok || pom.InputSnapshot != want.pom || jar.InputSnapshot != want.jar || jar.Location.Path != pom.Location.Path+".jar" || jar.NodeID != want.descriptor {
			t.Fatalf("extension resource verification lost: %+v", issue)
		}
		if name == "gson" && (issue.Incomplete() || !strings.Contains(issue.Message, "afterProjectsRead") || !strings.Contains(issue.Message, "explicit target facts")) {
			t.Fatalf("verified OS transformation boundary lost: %+v", issue)
		}
		seen[pom.Location.Path] = true
	}
	if len(seen) != len(expected) {
		t.Fatalf("extension reviews missing: got=%v want=%v", seen, expected)
	}
}

type additionalPublicProject struct {
	name, commit, status                         string
	components, projects, nodes, relations, gaps int
}

func additionalPublicProjects() []additionalPublicProject {
	return []additionalPublicProject{
		{"gson", "828a97be0f8d58108b140b77df8dc76b657f4a87", inventory.StatusComplete, 58, 7, 1760, 2768, 0},
		{"jackson-databind", "091d968751ef00150d22a788fe7f45b7cdcb337a", inventory.StatusComplete, 29, 1, 120, 192, 0},
		{"commons-collections", "cab58b3a8093a2f6b84f12783a3fb358747310f7", inventory.StatusComplete, 5, 1, 6, 5, 0},
		{"netty-tcnative", "593db1e4ef822646ee3d209cefcfff021e3d4dba", inventory.StatusComplete, 23, 6, 592, 712, 0},
		// v10+ no longer forks this explicit target for unused parent properties;
		// the same 181 dependency identities occupy one scenario, not two.
		{"spring-cloud-openfeign", "ebd5c63de661ea839ea9ea7ddc4b90bc231ad48c", inventory.StatusComplete, 181, 5, 255, 534, 0},
	}
}
