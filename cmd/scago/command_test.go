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
)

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
