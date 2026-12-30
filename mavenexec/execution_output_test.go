package mavenexec

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/inventory"
)

type protocolCommandRunner struct {
	fixture                  *fixtureCommandRunner
	stdout, stderr, combined string
	metadataOut, metadataErr string
}

func (runner protocolCommandRunner) Run(ctx context.Context, invocation processrunner.Invocation, options processrunner.RunOptions) (processrunner.Result, error) {
	if slices.Contains(commandArguments(runner.fixture.t, invocation), versionArgument) {
		if err := writeProtocolOutput(invocation, runner.stdout, runner.stderr); err != nil {
			return processrunner.Result{}, err
		}
		return processrunner.Result{Snapshot: processrunner.Snapshot{State: processrunner.StateSuccess}, Output: []byte(runner.combined)}, nil
	}
	result, err := runner.fixture.Run(ctx, invocation, options)
	if writeErr := writeProtocolOutput(invocation, runner.metadataOut, runner.metadataErr); writeErr != nil {
		return result, writeErr
	}
	result.Output = []byte("interleaved raw log without intact protocol lines")
	return result, err
}

func writeProtocolOutput(invocation processrunner.Invocation, stdout, stderr string) error {
	for _, stream := range []struct {
		writer io.Writer
		text   string
	}{{invocation.Stdout, stdout}, {invocation.Stderr, stderr}} {
		if stream.writer == nil {
			continue
		}
		if _, err := io.WriteString(stream.writer, stream.text); err != nil {
			return err
		}
	}
	return nil
}

func TestCommandProtocolUsesSeparateBoundedStreams(t *testing.T) {
	const warning = "[WARNING] The POM for g:a:jar:1 is missing, no dependency information available\n"
	for _, test := range []struct {
		name, stdout, stderr, combined, metadataOut, metadataErr, version, status string
	}{
		{"interleaved startup", commandVersionOutput, "Picked up _JAVA_OPTIONS: \n", "Picked up _JAVA_OPTIONSApache Maven 3.9.9\n: \n", "", "", "3.9.9", inventory.StatusComplete},
		{"stderr cannot establish runtime", "", commandVersionOutput, commandVersionOutput, "", "", "", inventory.StatusPartial},
		{"stdout truncated", strings.Repeat("x", processrunner.DefaultCaptureBytes) + commandVersionOutput, "", commandVersionOutput, "", "", "", inventory.StatusPartial},
		{"runtime known but output truncated", commandVersionOutput + strings.Repeat("x", processrunner.DefaultCaptureBytes), "", commandVersionOutput, "", "", "3.9.9", inventory.StatusPartial},
		{"stdout metadata warning", commandVersionOutput, "", commandVersionOutput, warning, "", "3.9.9", inventory.StatusPartial},
		{"stderr metadata warning", commandVersionOutput, "", commandVersionOutput, "", warning, "3.9.9", inventory.StatusPartial},
	} {
		t.Run(test.name, func(t *testing.T) {
			sources, options, fixture := nativeFixture(t)
			options.Runner = protocolCommandRunner{fixture: fixture, stdout: test.stdout, stderr: test.stderr, combined: test.combined, metadataOut: test.metadataOut, metadataErr: test.metadataErr}
			result, err := Resolve(context.Background(), sources, options)
			if err != nil || result.Status != test.status || len(result.Document.Components) != 1 || result.Document.Resolution.Maven.Command.MavenVersion != test.version {
				t.Fatalf("error=%v status=%s components=%d command=%+v diagnostics=%+v", err, result.Status, len(result.Document.Components), result.Document.Resolution.Maven.Command, result.AllDiagnostics())
			}
			restored, _ := persistAuditResult(t, result)
			matching := inventory.ForMatching(restored.Document)
			if restored.Status != test.status || len(matching.Components) != 1 || matching.Components[0].PURL != "pkg:maven/test/library@2" {
				t.Fatal("runtime observation changed saved coverage or known candidates")
			}
		})
	}
}
