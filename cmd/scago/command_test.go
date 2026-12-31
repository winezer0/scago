package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenanalysis"
)

func TestUnifiedCLISelectionAndReport(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "pom.xml"), []byte(`<project><groupId>example</groupId><artifactId>root</artifactId><version>1</version></project>`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, reason string
		args         []string
	}{
		{"default", "static_requested", nil},
		{"auto denied", "execution_not_permitted", []string{"-maven-mode", "auto"}},
		{"auto tools absent", "tools_unavailable", []string{"-maven-mode", "auto", "-allow-maven-execution", "-allow-project-repositories"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := append([]string{"-path", directory, "-maven-offline", "-format", mavenanalysis.FormatJSON, "-direct-only"}, test.args...)
			if code := execute(t.Context(), args, &stdout, &stderr); code != exitEmpty {
				t.Fatalf("code=%d stderr=%s", code, stderr.String())
			}
			var report mavenanalysis.Report
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if report.Reason != test.reason || report.SelectedMode != mavenanalysis.Static || len(report.Attempts) != 1 || report.Result.Scope == nil {
				t.Fatalf("report=%+v", report)
			}
		})
	}
	var stdout, stderr bytes.Buffer
	if code := execute(t.Context(), []string{"-path", directory, "-maven-mode", "native", "-maven-offline"}, &stdout, &stderr); code != exitFailure || stdout.Len() != 0 {
		t.Fatalf("unpermitted native execution: %d %s", code, stderr.String())
	}
}

func TestCommandFlagsRemainExplicitAndStaticByDefault(t *testing.T) {
	flags := flag.NewFlagSet("test", flag.ContinueOnError)
	command := bindCommandFlags(flags)
	sources := fstest.MapFS{"pom.xml": {Data: []byte(`<project><groupId>g</groupId><artifactId>a</artifactId><version>1</version></project>`)}}
	result, err := command.resolve(context.Background(), sources, maven.ResolveOptions{})
	if err != nil || result.Status != inventory.StatusComplete || result.Document.Resolution.Maven.Mode != inventory.MavenModeStatic {
		t.Fatalf("default changed: %v %s", err, result.Status)
	}
	if err = flags.Parse([]string{"-maven-home", "explicit"}); err != nil {
		t.Fatal(err)
	}
	if _, err = command.resolve(context.Background(), sources, maven.ResolveOptions{}); err == nil || err.Error() != commandOnlyOptions {
		t.Fatalf("command option silently ignored: %v", err)
	}
	command.enabled = true
	if _, err = command.resolve(context.Background(), sources, maven.ResolveOptions{}); err == nil {
		t.Fatal("native execution without explicit tool/context accepted")
	}
}

// TestNativeCommandCLIIntegration is opt-in and executes only the same reviewed
// synthetic reactor as the SDK oracle. Routine tests never discover native tools.
func TestNativeCommandCLIIntegration(t *testing.T) {
	output := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_OUTPUT")
	if output == "" {
		t.Skip("explicit synthetic native-command CLI oracle is not configured")
	}
	directory, err := os.MkdirTemp(output, "cli-command-")
	if err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(directory, "settings.xml")
	address := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_REPO_URL")
	if strings.ContainsAny(address, "<>&\"") {
		t.Fatal("unsafe oracle repository address")
	}
	if err = os.WriteFile(settings, []byte(`<settings><mirrors><mirror><id>oracle</id><mirrorOf>*</mirrorOf><url>`+address+`</url></mirror></mirrors></settings>`), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := execute(context.Background(), []string{"-path", os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_SOURCE"), "-format", inventory.FormatResultJSON,
		"-maven-command", "-maven-home", os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_HOME"), "-java-executable", os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_JAVA"),
		"-maven-local-repository", os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_REPOSITORY"), "-maven-settings", settings, "-allow-project-repositories"}, &stdout, &stderr)
	if err = os.WriteFile(filepath.Join(directory, "result.json"), stdout.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, "stderr.log"), stderr.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	var result inventory.Result
	if err = json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("CLI JSON=%v exit=%d stderr=%s", err, code, stderr.String())
	}
	if code != exitComplete || result.Status != inventory.StatusComplete || len(result.Document.Components) != 6 || len(result.Document.Graphs) != 3 || result.Document.Resolution.Maven.Command.JavaVersion == "" {
		t.Fatalf("CLI exit=%d status=%s components=%d graphs=%d stderr=%s diagnostics=%+v", code, result.Status, len(result.Document.Components), len(result.Document.Graphs), stderr.String(), result.AllDiagnostics())
	}
	t.Logf("preserved native CLI oracle: %s", directory)
}

func TestCLICommandHelpDescribesExecutionConsent(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute(context.Background(), []string{"-help"}, &stdout, &stderr); code != exitComplete {
		t.Fatal(code)
	}
	for _, text := range []string{flagMavenCommand, flagMavenHome, flagJavaExecutable, "requires -allow-project-repositories"} {
		if !strings.Contains(stderr.String(), text) {
			t.Fatalf("help missing %s", text)
		}
	}
}

// TestStandardMavenCLIStartupIntegration is opt-in and uses only a synthetic
// project. It exercises CLI tool fallback, both project launcher files and JSON
// output; the pinned inspection plugins may be fetched from Central.
func TestStandardMavenCLIStartupIntegration(t *testing.T) {
	home, java := os.Getenv("SCAGO_MAVEN_LAUNCH_HOME"), os.Getenv("SCAGO_MAVEN_LAUNCH_JAVA")
	if home == "" || java == "" {
		t.Skip("explicit Maven/JDK launcher integration is not configured")
	}
	t.Setenv("MAVEN_HOME", home)
	t.Setenv("M2_HOME", "")
	t.Setenv("JAVA_HOME", filepath.Dir(filepath.Dir(java)))
	source := t.TempDir()
	files := map[string]string{
		"pom.xml":           `<project><modelVersion>4.0.0</modelVersion><groupId>${native.group}</groupId><artifactId>root</artifactId><version>${native.version}</version></project>`,
		".mvn/maven.config": "-Dnative.version=2\n",
		".mvn/jvm.config":   "-Dnative.group=launcher.native\n",
	}
	for name, content := range files {
		filename := filepath.Join(source, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	arguments := []string{"-path", source, "-maven-command", "-allow-project-repositories", "-format", inventory.FormatResultJSON, "-timeout", "3m"}
	if frozen := os.Getenv("SCAGO_MAVEN_LAUNCH_REPOSITORY"); frozen != "" {
		arguments = append(arguments, "-maven-local-repository", frozen, "-"+flagMavenOffline)
	}
	code := execute(context.Background(), arguments, &stdout, &stderr)
	var result inventory.Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("CLI JSON=%v exit=%d stderr=%s", err, code, stderr.String())
	}
	if code != exitEmpty || result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 1 || len(result.Document.ProjectComponents) != 1 || result.Document.ProjectComponents[0].PURL != "pkg:maven/launcher.native/root@2" {
		t.Fatalf("CLI startup exit=%d result=%+v stderr=%s", code, result, stderr.String())
	}
	for name, expected := range files {
		actual, err := os.ReadFile(filepath.Join(source, filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(actual, []byte(expected)) {
			t.Fatalf("caller source changed: %s %v", name, err)
		}
	}
}
