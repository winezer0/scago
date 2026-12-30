package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/scago/inventory"
)

type publicSourceProject struct {
	name, commit, version        string
	modules                      []string
	components, nodes, relations int
}

func publicSourceProjects() []publicSourceProject {
	return []publicSourceProject{
		{"junit4", "05fe2a64f59127c02135be22f416e91260d6ede6", "4.13.2", []string{"junit"}, 2, 3, 3},
		{"commons-lang", "c8774fa74adbbbcd4e5f915ab6bc3aa10d877419", "3.14.0", []string{"commons-lang3"}, 20, 21, 33},
		{"httpcore", "8fd744d10241e723159c2030f6476fbe903e6ca9", "5.2.4", []string{"httpcore5-parent", "httpcore5", "httpcore5-h2", "httpcore5-reactive", "httpcore5-testing"}, 22, 77, 118},
		{"guava", "0c33dd12b193402cdf6962d43d69743521aa2f76", "33.2.1-jre", []string{"guava-parent", "guava", "guava-bom", "guava-gwt", "guava-testlib", "guava-tests"}, 104, 143, 259},
	}
}

// Public source acceptance reads complete, clean checkouts at immutable commits.
// It never runs project builds, extensions, hooks, or an older scanner. Counts
// are observed regression baselines; explicit graph assertions below validate
// selected reactor, management, optional and scope semantics against source POMs.
func TestPublicSourceProjects(t *testing.T) {
	checkoutRoot := os.Getenv("SCAGO_PUBLIC_MAVEN_SOURCES")
	if checkoutRoot == "" {
		t.Skip("set SCAGO_PUBLIC_MAVEN_SOURCES to the pinned checkout directory")
	}
	repository := os.Getenv("SCAGO_PUBLIC_MAVEN_REPO")
	if repository == "" {
		repository = centralURL
	}
	for _, project := range publicSourceProjects() {
		t.Run(project.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
			defer cancel()
			root := filepath.Join(checkoutRoot, project.name)
			git := func(args ...string) string {
				t.Helper()
				output, err := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...).CombinedOutput()
				if err != nil {
					t.Fatalf("verify source checkout: %v %s", err, output)
				}
				return strings.TrimSpace(string(output))
			}
			if commit := git("rev-parse", "HEAD"); commit != project.commit {
				t.Fatalf("source commit=%s want=%s", commit, project.commit)
			}
			if dirty := git("status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching"); dirty != "" {
				t.Fatalf("source checkout must be clean: %s", dirty)
			}
			data, err := os.ReadFile(filepath.Join(root, "pom.xml"))
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("commit=%s root POM SHA256=%x repository=%s", project.commit, sha256.Sum256(data), repository)
			temp := t.TempDir()
			environment, output := filepath.Join(temp, "environment.json"), filepath.Join(temp, "result.json")
			if err := os.WriteFile(environment, []byte(`{"jdk":"17","os":{"name":"Linux","arch":"amd64"}}`), 0600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			code := execute(ctx, []string{"-path", filepath.Join(root, "pom.xml"), "-repo", repository, "-maven-environment", environment, "-format", inventory.FormatResultJSON, "-out", output, "-timeout", "8m"}, &stdout, &stderr)
			encoded, err := os.ReadFile(output)
			if err != nil {
				t.Fatalf("CLI exit=%d stderr=%s read=%v", code, stderr.String(), err)
			}
			var result inventory.Result
			if err := json.Unmarshal(encoded, &result); err != nil {
				t.Fatal(err)
			}
			if result.Status != inventory.StatusComplete || code != exitComplete || stdout.Len() != 0 {
				t.Fatalf("status=%s exit=%d stderr=%s", result.Status, code, stderr.String())
			}
			result = assertPublicToolScope(t, result, project.name, false)
			doc := result.Document
			if len(doc.Components) != project.components || len(doc.Nodes) != project.nodes || len(doc.Relations) != project.relations {
				t.Fatalf("baseline changed: components=%d nodes=%d relations=%d", len(doc.Components), len(doc.Nodes), len(doc.Relations))
			}
			var modules []string
			for _, component := range doc.ProjectComponents {
				if component.Version != project.version {
					t.Fatalf("source project version changed: %+v", component)
				}
				modules = append(modules, component.Name)
			}
			sort.Strings(modules)
			sort.Strings(project.modules)
			if !reflect.DeepEqual(modules, project.modules) {
				t.Fatalf("selected modules=%v want=%v", modules, project.modules)
			}
			gaps := 0
			for _, diagnostic := range result.AllDiagnostics() {
				if !diagnostic.Incomplete() {
					continue
				}
				gaps++
				t.Fatalf("unexpected coverage gap: %+v", diagnostic)
			}
			assertSourceGraphContexts(t, doc)
			if project.name == "httpcore" {
				assertHTTPCoreSourceGraph(t, doc)
			}
			if project.name == "guava" {
				rootNode := sourceNode(t, doc, "guava/pom.xml", "guava", project.version)
				if !rootNode.Project || rootNode.Context["maven_packaging"] != "bundle" {
					t.Fatal("verified bundle packaging evidence missing")
				}
				modelled := 0
				for _, diagnostic := range result.AllDiagnostics() {
					if diagnostic.Code == "mvn_extension_modelled" {
						modelled++
						assertBundleProof(t, diagnostic)
					}
				}
				if modelled != 1 {
					t.Fatal("verified source bundle capability missing")
				}
				node := sourceNode(t, doc, "guava-gwt/pom.xml", "guava", "33.2.1-jre")
				assertPublicReactorSource(t, node, root, "guava/pom.xml")
				excluded := false
				for _, declaration := range doc.Declarations {
					excluded = excluded || declaration.Reason == "excluded_by_path" && strings.HasPrefix(declaration.SubjectPURL, "pkg:maven/com.google.guava/guava?")
				}
				if !excluded {
					t.Fatal("path exclusion of published Guava lost while retaining source reactor dependency")
				}
			}
			t.Logf("saved/read back CLI exit=%d status=%s projects=%d components=%d nodes=%d relations=%d gaps=%d", code, result.Status, len(modules), len(doc.Components), len(doc.Nodes), len(doc.Relations), gaps)
		})
	}
}

// The first reference identifies the consumed model. Later references may add
// dependency declarations, version variables and inherited source evidence.
func assertPublicReactorSource(t *testing.T, node inventory.Node, checkout, path string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(checkout, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	if node.Project || len(node.Evidence) == 0 {
		t.Fatalf("reactor dependency is missing its consumed model: %+v", node)
	}
	proof := node.Evidence[0]
	snapshot := fmt.Sprintf("%x", sha256.Sum256(data))
	if proof.Kind != inventory.EvidenceManifest || proof.Location == nil || proof.Location.Path != path || proof.InputSnapshot != snapshot || proof.Location.Snapshot != snapshot {
		t.Fatalf("reactor dependency did not use the pinned source POM: %+v", node)
	}
}

func assertBundleProof(t *testing.T, issue inventory.Diagnostic) {
	t.Helper()
	if issue.Incomplete() || len(issue.Evidence) != 3 || issue.Evidence[1].InputSnapshot != "abfe5e1d66f7e2679f05af7129830956079802400b54bdf7c1241b5aac63cb95" || issue.Evidence[2].InputSnapshot != "28a5ca8bb7e2c34f667c6634221f7036a04597791d9a6e456eb26a4af2eb057b" || issue.Evidence[2].NodeID != "META-INF/plexus/components.xml" {
		t.Fatalf("bundle classification lacks byte provenance: %+v", issue)
	}
}

func assertSourceGraphContexts(t *testing.T, doc inventory.Document) {
	t.Helper()
	for id, value := range inventory.DeclarationResolutions(doc) {
		if value.Conflict || value.Excluded || value.Version == "" || value.PURL == "" || value.ComponentID == "" || value.NodeID == "" {
			t.Fatalf("public project declaration query disagrees with graph: %s %+v", id, value)
		}
	}
	nodes := map[string]inventory.Node{}
	for _, node := range doc.Nodes {
		nodes[node.ID] = node
	}
	for _, relation := range doc.Relations {
		from, to := nodes[relation.From], nodes[relation.To]
		if from.Context["module"] == "" || from.Context["module"] != to.Context["module"] || from.Context["scenario"] != to.Context["scenario"] || from.Context["entry"] != to.Context["entry"] {
			t.Fatalf("graph crossed module/target boundaries: %+v", relation)
		}
	}
}

func sourceNode(t *testing.T, doc inventory.Document, module, name, version string) inventory.Node {
	t.Helper()
	components := map[string]inventory.Component{}
	for _, c := range append(append([]inventory.Component(nil), doc.Components...), doc.ProjectComponents...) {
		components[c.ID] = c
	}
	for _, node := range doc.Nodes {
		c := components[node.ComponentID]
		if node.Context["module"] == module && c.Name == name && c.Version == version {
			return node
		}
	}
	t.Fatalf("missing %s:%s in %s", name, version, module)
	return inventory.Node{}
}

func assertHTTPCoreSourceGraph(t *testing.T, doc inventory.Document) {
	t.Helper()
	module := "httpcore5-testing/pom.xml"
	h2, core := sourceNode(t, doc, module, "httpcore5-h2", "5.2.4"), sourceNode(t, doc, module, "httpcore5", "5.2.4")
	found := false
	for _, edge := range doc.Relations {
		found = found || edge.From == h2.ID && edge.To == core.ID
	}
	if !found || h2.Evidence[0].Location.Path != "httpcore5-h2/pom.xml" {
		t.Fatal("reactor H2 -> core dependency/source evidence missing")
	}
	conscrypt := sourceNode(t, doc, "httpcore5-h2/pom.xml", "conscrypt-openjdk-uber", "2.5.2")
	optional := false
	for _, c := range doc.Components {
		for _, declaration := range c.Declarations {
			optional = optional || declaration.NodeID == conscrypt.ID && declaration.Optional != nil && *declaration.Optional && declaration.EffectiveScope == "compile"
		}
	}
	if !optional || sourceNode(t, doc, module, "conscrypt-openjdk-uber", "2.5.2").Context["maven_scope"] != "test" {
		t.Fatal("direct optional or non-propagation scope changed")
	}
	mediated, winner := false, false
	for _, decision := range doc.Decisions {
		mediated = mediated || decision.Original == "1.0.3" && decision.Effective == "1.0.4" && decision.Context["module"] == module && len(decision.Evidence) == 1 && decision.Evidence[0].Location.Path == "io.reactivex.rxjava2:rxjava:2.2.21"
	}
	// These are equally near paths. The reactive module is declared before
	// RxJava 2 in the testing POM, so its explicit 1.0.4 wins over 1.0.3.
	selected := sourceNode(t, doc, module, "reactive-streams", "1.0.4")
	for _, c := range doc.Components {
		for _, declaration := range c.Declarations {
			winner = winner || declaration.NodeID == selected.ID && declaration.Version == "1.0.4" && len(declaration.Evidence) == 1 && declaration.Evidence[0].Location.Path == "httpcore5-reactive/pom.xml"
		}
	}
	if !mediated || !winner {
		t.Fatal("reactive-streams nearest/first arbitration or source evidence missing")
	}
}
