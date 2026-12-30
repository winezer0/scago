package mavenexec

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenconfig"
)

// This opt-in SDK control retains the actual paired trees for investigating
// public reactor failures. It reuses the synthetic oracle's process adapter.
func TestPublicOpenFeignCommandIntegration(t *testing.T) {
	output := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_OUTPUT")
	if os.Getenv("SCAGO_PUBLIC_MAVEN_COMMAND") != "1" || output == "" {
		t.Skip("explicit public native-command capture is not configured")
	}
	directory, err := os.MkdirTemp(output, "openfeign-sdk-")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	session, err := mavenconfig.Prepare(ctx, mavenconfig.Config{UserSettings: os.Getenv("SCAGO_PUBLIC_MAVEN_COMMAND_SETTINGS"),
		Resolve: maven.ResolveOptions{Options: maven.Options{Path: "."}, Workspace: true, AllowProjectRepositories: true}})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := Resolve(ctx, os.DirFS(filepath.Join("..", "testdata", "maven_projects", "spring-cloud-openfeign")), Options{
		Resolve: session.Options, MavenHome: os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_HOME"), JavaExecutable: os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_JAVA"),
		Runner: &oracleCommandRunner{directory: directory}, Timeout: 7 * time.Minute,
	})
	data, encodeErr := json.Marshal(result)
	if encodeErr != nil {
		t.Fatal(encodeErr)
	}
	if writeErr := os.WriteFile(filepath.Join(directory, "result.json"), data, 0600); writeErr != nil {
		t.Fatal(writeErr)
	}
	if err != nil || result.Status != inventory.StatusComplete {
		t.Fatalf("public SDK error=%v status=%s diagnostics=%+v evidence=%s", err, result.Status, result.AllDiagnostics(), directory)
	}
	t.Logf("public SDK complete; native paired trees retained at %s", directory)
}
