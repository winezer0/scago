package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/scago/inventory"
)

// TestPublicCommandProjects executes inspection goals only for explicitly opted-in,
// pinned clean public sources. Native JVM/OS selection stays independent of the
// static two-environment regression and its old-engine comparison artifacts.
func TestPublicCommandProjects(t *testing.T) {
	root := os.Getenv("SCAGO_PUBLIC_MAVEN_COMMAND_SOURCES")
	if root == "" {
		t.Skip("explicit public native-command source root is not configured")
	}
	for _, project := range publicSourceProjects()[:3] {
		t.Run(project.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
			defer cancel()
			source := filepath.Join(root, project.name)
			git := func(arguments ...string) string {
				t.Helper()
				output, err := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-C", source}, arguments...)...).CombinedOutput()
				if err != nil {
					t.Fatalf("source verification: %v", err)
				}
				return strings.TrimSpace(string(output))
			}
			if git("rev-parse", "HEAD") != project.commit || git("status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching") != "" {
				t.Fatal("source must be pinned and clean")
			}
			directory, err := os.MkdirTemp(os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_OUTPUT"), "public-command-"+project.name+"-")
			if err != nil {
				t.Fatal(err)
			}
			filename := filepath.Join(directory, "result.json")
			arguments := []string{"-path", source, "-out", filename, "-format", inventory.FormatResultJSON, "-maven-command", "-maven-home", os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_HOME"), "-java-executable", os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_JAVA"), "-allow-project-repositories", "-timeout", "8m"}
			if repository := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_REPOSITORY"); repository != "" {
				arguments = append(arguments, "-maven-local-repository", repository)
			}
			if settings := os.Getenv("SCAGO_PUBLIC_MAVEN_COMMAND_SETTINGS"); settings != "" {
				arguments = append(arguments, "-maven-settings", settings)
			}
			var stdout, stderr bytes.Buffer
			code := execute(ctx, arguments, &stdout, &stderr)
			if err = os.WriteFile(filepath.Join(directory, "stderr.log"), stderr.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			var result inventory.Result
			saved, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(saved, &result); err != nil {
				t.Fatalf("native JSON=%v exit=%d stderr=%s evidence=%s", err, code, stderr.String(), directory)
			}
			if err = result.Validate(); err != nil {
				t.Fatal(err)
			}
			if code != exitComplete || stdout.Len() != 0 || result.Status != inventory.StatusComplete || result.Document.Resolution.Maven.Mode != inventory.MavenModeCommand {
				t.Fatalf("native exit=%d status=%s diagnostics=%+v evidence=%s", code, result.Status, result.AllDiagnostics(), directory)
			}
			view, err := result.ForScope(inventory.Scope{ExcludeTools: true})
			if err != nil || len(view.Document.Components) != project.components {
				t.Fatalf("native dependencies=%d want=%d scope error=%v evidence=%s", len(view.Document.Components), project.components, err, directory)
			}
			assertPublicNativeIdentities(t, view.Document, project.name)
			assertPublicNativeModules(t, result.Document, project)
			assertSourceGraphContexts(t, result.Document)
			if git("status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching") != "" {
				t.Fatal("native execution changed source checkout")
			}
			t.Logf("commit=%s native=%s/JDK%s candidates=%d dependencies=%d evidence=%s", project.commit, result.Document.Resolution.Maven.Command.MavenVersion, result.Document.Resolution.Maven.Command.JavaVersion, len(result.Document.Components), len(view.Document.Components), directory)
		})
	}
}

func assertPublicNativeIdentities(t *testing.T, document inventory.Document, project string) {
	t.Helper()
	expected := []string{"pkg:maven/org.hamcrest/hamcrest-core@1.3", "pkg:maven/org.hamcrest/hamcrest-library@1.3"}
	if project == "commons-lang" {
		expected = []string{"pkg:maven/org.junit.jupiter/junit-jupiter-api@5.10.0", "pkg:maven/org.junit-pioneer/junit-pioneer@1.9.1", "pkg:maven/org.apache.commons/commons-lang3@3.13.0", "pkg:maven/org.openjdk.jmh/jmh-core@1.37"}
	}
	if project == "httpcore" {
		expected = []string{"pkg:maven/org.conscrypt/conscrypt-openjdk-uber@2.5.2", "pkg:maven/org.reactivestreams/reactive-streams@1.0.4", "pkg:maven/commons-cli/commons-cli@1.5.0", "pkg:maven/io.reactivex.rxjava2/rxjava@2.2.21", "pkg:maven/io.reactivex.rxjava3/rxjava@3.1.6"}
	}
	for _, purl := range expected {
		if !slices.ContainsFunc(document.Components, func(component inventory.Component) bool { return component.PURL == purl }) {
			t.Fatalf("native selected version missing: %s", purl)
		}
	}
}

func assertPublicNativeModules(t *testing.T, document inventory.Document, project publicSourceProject) {
	t.Helper()
	expected := []string{"pom.xml"}
	if project.name == "httpcore" {
		expected = []string{"pom.xml", "httpcore5/pom.xml", "httpcore5-h2/pom.xml", "httpcore5-reactive/pom.xml", "httpcore5-testing/pom.xml"}
	}
	var modules []string
	for _, graph := range document.Graphs {
		if graph.Entry != "pom.xml" {
			t.Fatalf("native entry boundary: %+v", graph)
		}
		modules = append(modules, graph.Module)
	}
	slices.Sort(modules)
	slices.Sort(expected)
	if !slices.Equal(modules, expected) || len(document.ProjectComponents) != len(project.modules) {
		t.Fatalf("native modules=%v want=%v projects=%d", modules, expected, len(document.ProjectComponents))
	}
	var names []string
	for _, component := range document.ProjectComponents {
		if component.Version != project.version {
			t.Fatalf("native reactor version: %+v", component)
		}
		names = append(names, component.Name)
	}
	wantNames := slices.Clone(project.modules)
	slices.Sort(names)
	slices.Sort(wantNames)
	if !slices.Equal(names, wantNames) {
		t.Fatalf("native reactor projects=%v want=%v", names, wantNames)
	}
}
