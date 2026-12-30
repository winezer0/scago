package mavenexec

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/inventory"
)

type managedHelperRunner struct {
	fixture *fixtureCommandRunner
	cancel  context.CancelFunc
}

func (runner managedHelperRunner) Run(ctx context.Context, invocation processrunner.Invocation, options processrunner.RunOptions) (processrunner.Result, error) {
	produced, err := runner.fixture.Run(ctx, invocation, options)
	if err != nil || slices.Contains(commandArguments(runner.fixture.t, invocation), versionArgument) {
		return produced, err
	}
	binary, err := os.Executable()
	if err != nil {
		return processrunner.Result{}, err
	}
	invocation.Binary, invocation.Args = binary, []string{"-test.run=^TestNativeProcessHelper$"}
	invocation.Environment["SCAGO_PROCESS_HELPER"] = "1"
	if runner.cancel != nil {
		timer := time.AfterFunc(100*time.Millisecond, runner.cancel)
		defer timer.Stop()
	}
	return (processrunner.ProcessRunner{}).Run(ctx, invocation, options)
}

func TestNativeProcessHelper(t *testing.T) {
	if os.Getenv("SCAGO_PROCESS_HELPER") != "1" {
		return
	}
	time.Sleep(time.Minute)
}

func TestCommandUsesProcesskitForTimeoutAndCancellation(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		t.Run(strconv.FormatBool(canceled), func(t *testing.T) {
			sources, options, fixture := nativeFixture(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			runner := managedHelperRunner{fixture: fixture}
			options.Timeout = 2 * time.Second
			if canceled {
				runner.cancel = cancel
			}
			options.Runner = runner
			started := time.Now()
			result, err := Resolve(ctx, sources, options)
			if time.Since(started) > 15*time.Second {
				t.Fatal("process cleanup exceeded bound")
			}
			if canceled {
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("cancel=%v", err)
				}
			} else if err != nil || result.Status != inventory.StatusPartial || len(result.Document.Components) != 1 {
				t.Fatalf("timeout=%v %s", err, result.Status)
			}
			for _, directory := range fixture.paths {
				if _, err := os.Stat(directory); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("temporary workspace remained after process cleanup")
				}
			}
		})
	}
}

func TestNativeMissingMetadataAndTruncatedLogsStayPartial(t *testing.T) {
	for _, output := range []string{"[WARNING] The POM for g:a:jar:1 is missing, no dependency information available", "[WARNING] Failed to read artifact descriptor for g:a:jar:1", "harmless warning"} {
		want := strings.Contains(output, "POM for") || strings.Contains(output, "descriptor")
		if incompleteNativeMetadata(nativeCommandResult{stdout: []byte(output)}) != want {
			t.Fatalf("metadata warning=%s", output)
		}
	}
	if !incompleteNativeMetadata(nativeCommandResult{Result: processrunner.Result{Snapshot: processrunner.Snapshot{Truncated: true}}}) {
		t.Fatal("truncated native log claimed complete metadata")
	}
}

func TestCommandEnvironmentAffectsFingerprintWithoutExposingValues(t *testing.T) {
	sources, options, _ := nativeFixture(t)
	t.Setenv("SCAGO_NATIVE_ENVIRONMENT_FACT", "private-one")
	first, err := Resolve(context.Background(), sources, options)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SCAGO_NATIVE_ENVIRONMENT_FACT", "private-two")
	second, err := Resolve(context.Background(), sources, options)
	if err != nil {
		t.Fatal(err)
	}
	if first.Document.Resolution.Fingerprint == second.Document.Resolution.Fingerprint {
		t.Fatal("actual environment was omitted from native context identity")
	}
	options.Environment = map[string]string{"SCAGO_NATIVE_ENVIRONMENT_FACT": "private-one", "MAVEN_OPTS": "must-be-cleared"}
	third, err := Resolve(context.Background(), sources, options)
	if err != nil || first.Document.Resolution.Fingerprint != third.Document.Resolution.Fingerprint {
		t.Fatalf("explicit overrides or cleared launcher variable changed meaning: %v", err)
	}
}
