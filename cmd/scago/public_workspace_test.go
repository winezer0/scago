package main

import (
	"bytes"
	"context"
	"encoding/json"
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

func TestPublicWorkspaceProjects(t *testing.T) {
	checkouts := os.Getenv("SCAGO_PUBLIC_MAVEN_SOURCES")
	if checkouts == "" {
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
			root := filepath.Join(checkouts, project.name)
			for _, check := range []struct {
				args []string
				want string
			}{
				{[]string{"rev-parse", "HEAD"}, project.commit},
				{[]string{"status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching"}, ""},
			} {
				data, err := exec.CommandContext(ctx, "git", append([]string{"-C", root}, check.args...)...).CombinedOutput()
				if err != nil || strings.TrimSpace(string(data)) != check.want {
					t.Fatalf("checkout verification: %v %s", err, data)
				}
			}
			temp := t.TempDir()
			environment := filepath.Join(temp, "environment.json")
			output := filepath.Join(temp, "result.json")
			if err := os.WriteFile(environment, []byte(`{"jdk":"17","os":{"name":"Linux","arch":"amd64"}}`), 0600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			code := execute(ctx, []string{"-path", root, "-repo", repository, "-maven-environment", environment, "-format", inventory.FormatResultJSON, "-out", output, "-timeout", "8m"}, &stdout, &stderr)
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatalf("exit=%d stderr=%s read=%v", code, &stderr, err)
			}
			var result inventory.Result
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			t.Logf("exit=%d status=%s components=%d projects=%d nodes=%d relations=%d analysis=%+v", code, result.Status, len(result.Document.Components), len(result.Document.ProjectComponents), len(result.Document.Nodes), len(result.Document.Relations), result.Document.Analysis)
			if code != exitComplete || result.Status != inventory.StatusComplete || !result.Document.Analysis.DiscoveryComplete || stdout.Len() != 0 {
				t.Fatalf("workspace gaps: %+v stderr=%s", result.AllDiagnostics(), &stderr)
			}
			result = assertPublicToolScope(t, result, project.name, true)
			var entries []string
			for _, entry := range result.Document.Analysis.Projects {
				entries = append(entries, entry.Entry)
				if entry.Status != inventory.StatusComplete || !entry.SelectionComplete {
					t.Fatalf("entry=%+v", entry)
				}
			}
			want := []string{"pom.xml"}
			if project.name == "guava" {
				want = []string{"android/pom.xml", "futures/failureaccess/pom.xml", "futures/listenablefuture1/pom.xml", "futures/listenablefuture9999/pom.xml", "pom.xml"}
			}
			sort.Strings(entries)
			if !reflect.DeepEqual(entries, want) {
				t.Fatalf("entries=%v want=%v", entries, want)
			}
			assertSourceGraphContexts(t, result.Document)
			if project.name == "guava" {
				if len(result.Document.Components) != 102 || len(result.Document.ProjectComponents) != 14 || len(result.Document.Nodes) != 211 || len(result.Document.Relations) != 380 {
					t.Fatal("Guava workspace regression counts changed; inspect source roles and graph semantics")
				}
				assertGuavaWorkspaceIsolation(t, result.Document)
			} else if len(result.Document.Components) != project.components || len(result.Document.Nodes) != project.nodes || len(result.Document.Relations) != project.relations {
				t.Fatal("workspace changed the single reactor's established graph")
			}
		})
	}
}

func assertGuavaWorkspaceIsolation(t *testing.T, document inventory.Document) {
	t.Helper()
	components := map[string]inventory.Component{}
	for _, group := range [][]inventory.Component{document.Components, document.ProjectComponents} {
		for _, c := range group {
			components[c.ID] = c
		}
	}
	android, jre := false, false
	sourceIDs, consumedIDs := map[string]bool{}, map[string]bool{}
	for _, node := range document.Nodes {
		component := components[node.ComponentID]
		if node.Project {
			sourceIDs[component.PURL] = true
		} else {
			consumedIDs[component.PURL] = true
		}
		if node.Context["module"] == "guava-gwt/pom.xml" && component.Name == "guava" && component.Version == "33.2.1-jre" {
			if node.Context["maven_entry"] != "pom.xml" || len(node.Evidence) != 1 || node.Evidence[0].Location.Path != "guava/pom.xml" {
				t.Fatalf("JRE source crossed entry: %+v", node)
			}
			jre = true
		}
		if node.Project && node.Context["module"] == "android/guava/pom.xml" && component.Version == "33.2.1-android" {
			android = true
		}
		if !node.Project && component.Name == "failureaccess" {
			if len(node.Evidence) != 1 || strings.HasPrefix(node.Evidence[0].Location.Path, "futures/") {
				t.Fatalf("independent futures source substituted published dependency: %+v", node)
			}
		}
	}
	if !android || !jre {
		t.Fatalf("lost Android/JRE source roles: android=%v jre=%v", android, jre)
	}
	for _, identity := range []string{"pkg:maven/com.google.guava/failureaccess@1.0.2", "pkg:maven/com.google.guava/listenablefuture@9999.0-empty-to-avoid-conflict-with-guava"} {
		if !sourceIDs[identity] || !consumedIDs[identity] {
			t.Fatalf("source classification erased a consumed dependency: %s", identity)
		}
	}
}
