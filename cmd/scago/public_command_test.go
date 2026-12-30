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
	for _, project := range publicSourceProjects()[:2] {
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
			arguments := []string{"-path", source, "-format", inventory.FormatResultJSON, "-maven-command", "-maven-home", os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_HOME"), "-java-executable", os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_JAVA"), "-allow-project-repositories", "-timeout", "8m"}
			if repository := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_REPOSITORY"); repository != "" {
				arguments = append(arguments, "-maven-local-repository", repository)
			}
			if settings := os.Getenv("SCAGO_PUBLIC_MAVEN_COMMAND_SETTINGS"); settings != "" {
				arguments = append(arguments, "-maven-settings", settings)
			}
			var stdout, stderr bytes.Buffer
			code := execute(ctx, arguments, &stdout, &stderr)
			if err = os.WriteFile(filepath.Join(directory, "result.json"), stdout.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(directory, "stderr.log"), stderr.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			var result inventory.Result
			if err = json.Unmarshal(stdout.Bytes(), &result); err != nil {
				t.Fatalf("native JSON=%v exit=%d stderr=%s evidence=%s", err, code, stderr.String(), directory)
			}
			if code != exitComplete || result.Status != inventory.StatusComplete || result.Document.Resolution.Maven.Mode != inventory.MavenModeCommand {
				t.Fatalf("native exit=%d status=%s diagnostics=%+v evidence=%s", code, result.Status, result.AllDiagnostics(), directory)
			}
			view, err := result.ForScope(inventory.Scope{ExcludeTools: true})
			if err != nil || len(view.Document.Components) != project.components {
				t.Fatalf("native dependencies=%d want=%d scope error=%v evidence=%s", len(view.Document.Components), project.components, err, directory)
			}
			assertPublicNativeIdentities(t, view.Document, project.name)
			for _, graph := range result.Document.Graphs {
				if graph.Entry != "pom.xml" || graph.Module != "pom.xml" {
					t.Fatalf("native source boundary: %+v", graph)
				}
			}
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
	for _, purl := range expected {
		if !slices.ContainsFunc(document.Components, func(component inventory.Component) bool { return component.PURL == purl }) {
			t.Fatalf("native selected version missing: %s", purl)
		}
	}
}
