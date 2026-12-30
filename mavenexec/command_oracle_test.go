package mavenexec

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenconfig"
	"github.com/winezer0/scago/mavenrepo"
)

type oracleCommandRunner struct {
	directory string
	calls     int
	workspace string
}

func (runner *oracleCommandRunner) Run(ctx context.Context, invocation processrunner.Invocation, options processrunner.RunOptions) (processrunner.Result, error) {
	result, err := (processrunner.ProcessRunner{}).Run(ctx, invocation, options)
	runner.calls++
	if writeErr := os.WriteFile(filepath.Join(runner.directory, fmt.Sprintf("command-%d.log", runner.calls)), result.Output, 0600); writeErr != nil {
		return result, writeErr
	}
	// The first invocation probes the runtime; subsequent calls inspect entries.
	// Capture from the owned home instead of decoding a Windows command line:
	// Java and Go interpret doubled embedded quotes differently.
	if runner.calls > 1 {
		root := filepath.Dir(invocation.Environment["HOME"])
		// Artifact collection must not replace the actual process outcome. Windows
		// os.DirFS rejects reserved artifact directory names that Java can create.
		capture := &commandWorkspace{}
		runner.workspace = filepath.Join(runner.directory, fmt.Sprintf("workspace-%d", runner.calls))
		if copyErr := capture.copy(context.Background(), os.DirFS(root), runner.workspace); copyErr != nil {
			return result, copyErr
		}
		data, marshalErr := json.Marshal(capture.diagnostics)
		if marshalErr != nil {
			return result, marshalErr
		}
		if writeErr := os.WriteFile(filepath.Join(runner.directory, "capture-diagnostics.json"), data, 0600); writeErr != nil {
			return result, writeErr
		}
	}
	return result, err
}

// TestNativeCommandIntegration is explicitly opt-in. It executes only the
// reviewed synthetic reactor, preserves output/cache in a new external directory,
// and exercises the public SDK composition and the real processkit adapter.
func TestNativeCommandIntegration(t *testing.T) {
	output := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_OUTPUT")
	if output == "" {
		t.Skip("explicit synthetic native-command oracle is not configured")
	}
	directory, err := os.MkdirTemp(output, "command-run-")
	if err != nil {
		t.Fatal(err)
	}
	source := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_SOURCE")
	local := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_REPOSITORY")
	sources, err := os.OpenRoot(source)
	if err != nil {
		t.Fatal(err)
	}
	defer sources.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	session, err := mavenconfig.Prepare(ctx, mavenconfig.Config{LocalRepository: local, Resolve: maven.ResolveOptions{Options: maven.Options{Path: "."}, Workspace: true, AllowProjectRepositories: true, Repository: maven.Repository{Offline: os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_OFFLINE") == "1"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if address := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_REPO_URL"); address != "" {
		session.Options.Repository.Settings.Mirrors = []mavenrepo.Mirror{{ID: "oracle", MirrorOf: "*", URL: address}}
	}
	result, err := Resolve(ctx, sources.FS(), Options{Resolve: session.Options, MavenHome: os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_HOME"), JavaExecutable: os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_JAVA"), Runner: &oracleCommandRunner{directory: directory}, Timeout: 7 * time.Minute})
	data, marshalErr := json.MarshalIndent(result, "", "  ")
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if writeErr := os.WriteFile(filepath.Join(directory, "result.json"), data, 0600); writeErr != nil {
		t.Fatal(writeErr)
	}
	t.Logf("preserved native oracle: %s", directory)
	if err != nil || result.Status != inventory.StatusComplete || len(result.Document.Components) != 6 || len(result.Document.Graphs) != 3 || len(result.Document.Nodes) != 10 || len(result.Document.Relations) != 7 {
		t.Fatalf("native command error=%v status=%s components=%d graphs=%d nodes=%d edges=%d diagnostics=%+v", err, result.Status, len(result.Document.Components), len(result.Document.Graphs), len(result.Document.Nodes), len(result.Document.Relations), result.AllDiagnostics())
	}
	var restored inventory.Result
	if err = json.Unmarshal(data, &restored); err != nil || restored.Validate() != nil {
		t.Fatalf("native result roundtrip=%v", err)
	}
	for _, graph := range restored.Document.Graphs {
		if graph.Entry != "pom.xml" || !slices.Contains([]string{"pom.xml", "left/pom.xml", "right/pom.xml"}, graph.Module) {
			t.Fatalf("wrong native module: %+v", graph)
		}
	}
	for _, scope := range []inventory.Scope{{DirectOnly: true}, {ExcludeDev: true}} {
		view, err := restored.ForScope(scope)
		if err != nil || len(view.Document.Components) != 4 {
			t.Fatalf("native scope=%+v error=%v components=%d", scope, err, len(view.Document.Components))
		}
	}
}
