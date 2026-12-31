package mavenanalysis

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenconfig"
	"github.com/winezer0/scago/mavenexec"
)

const sourcePOM = `<project><groupId>example</groupId><artifactId>root</artifactId><version>1</version><dependencies><dependency><groupId>example</groupId><artifactId>library</artifactId><version>1</version></dependency></dependencies></project>`
const libraryPOM = `<project><groupId>example</groupId><artifactId>library</artifactId><version>1</version></project>`
const versionOutput = "Apache Maven 3.9.9\nJava version: 21.0.7\nOS name: \"linux\", version: \"6\", arch: \"amd64\"\n"

type commandRunner struct {
	t             *testing.T
	calls         int
	fail, partial bool
	cancel        context.CancelFunc
}

func (runner *commandRunner) Run(ctx context.Context, invocation processrunner.Invocation, _ processrunner.RunOptions) (processrunner.Result, error) {
	runner.calls++
	if !invocation.ReplaceEnvironment {
		runner.t.Fatal("environment was not frozen/replaced")
	}
	if _, found := invocation.Environment["SCAGO_TEST_HOST_SECRET"]; found {
		runner.t.Fatal("host environment leaked")
	}
	args := testArguments(runner.t, invocation)
	success := processrunner.Result{Snapshot: processrunner.Snapshot{State: processrunner.StateSuccess}}
	if args[len(args)-1] == "--version" {
		_, err := io.WriteString(invocation.Stdout, versionOutput)
		return success, err
	}
	if runner.cancel != nil {
		runner.cancel()
		return processrunner.Result{}, ctx.Err()
	}
	if !runner.fail || runner.partial {
		for _, arg := range args {
			if file, ok := strings.CutPrefix(arg, "-Doutput="); ok {
				if err := os.WriteFile(file, []byte(`<project><groupId>example</groupId><artifactId>root</artifactId><version>1</version></project>`), 0600); err != nil {
					return success, err
				}
			}
			if suffix, ok := strings.CutPrefix(arg, "-DoutputFile=${project.file}"); ok {
				data := `{"groupId":"example","artifactId":"root","version":"1","type":"jar","children":[{"groupId":"example","artifactId":"library","version":"1","type":"jar","scope":"compile","optional":"false"}]}`
				if err := os.WriteFile(filepath.Join(invocation.Directory, "pom.xml")+suffix, []byte(data), 0600); err != nil {
					return success, err
				}
			}
		}
	}
	if runner.fail {
		return processrunner.Result{Snapshot: processrunner.Snapshot{State: processrunner.StateFailed, ExitCode: 1}}, errors.New("private-runner-error")
	}
	return success, nil
}

func analysisFixture(t *testing.T) (fstest.MapFS, Options, *commandRunner) {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"bin/mvn", "bin/mvn.cmd", "jdk/bin/java", "jdk/bin/java.exe"} {
		file := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	java := filepath.Join(home, "jdk", "bin", "java")
	if runtime.GOOS == "windows" {
		java += ".exe"
	}
	runner := &commandRunner{t: t}
	environment, err := mavenexec.PrepareEnvironment(mavenexec.EnvironmentOptions{})
	if err != nil {
		t.Fatal(err)
	}
	options := Options{Mode: Auto, AllowExecution: true, Resolve: maven.ResolveOptions{AllowProjectRepositories: true, Repository: maven.Repository{Offline: true}}, Command: mavenexec.Options{MavenHome: home, JavaExecutable: java, Environment: environment, Runner: runner}}
	return fstest.MapFS{"pom.xml": {Data: []byte(sourcePOM)}}, options, runner
}

func TestSelectionAndAttemptBoundaries(t *testing.T) {
	t.Setenv("SCAGO_TEST_HOST_SECRET", "private-value")
	for _, kind := range []string{"native", "native failure", "partial", "fallback", "denied", "target", "missing tools", "invalid tool", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			sources, options, runner := analysisFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch kind {
			case "native failure":
				options.Mode, runner.fail = Native, true
			case "partial":
				runner.fail, runner.partial = true, true
			case "fallback":
				runner.fail = true
			case "denied":
				options.AllowExecution = false
			case "target":
				options.Resolve.Environment.JDK = "17"
			case "missing tools":
				options.Command.MavenHome, options.Command.JavaExecutable = "", ""
			case "invalid tool":
				options.Command.MavenHome += "-missing"
			case "cancel":
				runner.cancel = cancel
			}
			report, err := Resolve(ctx, sources, options)
			if kind == "invalid tool" || kind == "cancel" {
				if err == nil || kind == "cancel" && !errors.Is(err, context.Canceled) {
					t.Fatalf("err=%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := Native
			if kind != "native" && kind != "native failure" && kind != "partial" {
				want = Static
			}
			if report.SelectedMode != want {
				t.Fatalf("selection=%s reason=%s", report.SelectedMode, report.Reason)
			}
			if kind == "partial" && report.Result.Status != inventory.StatusPartial {
				t.Fatal("partial native output lost")
			}
			if kind == "fallback" {
				if len(report.Attempts) != 2 || report.Attempts[0].Result.Document.Resolution.Maven.Mode != inventory.MavenModeCommand || report.Result.Document.Resolution.Maven.Mode != inventory.MavenModeStatic {
					t.Fatal("attempt graphs mixed")
				}
				if report.Result.Document.Resolution.Maven.Environment.JDK != "21.0.7" {
					t.Fatal("observed fallback target lost")
				}
			}
			if err := report.Validate(); err != nil {
				t.Fatalf("report=%v", err)
			}
			data, err := json.Marshal(report)
			if err != nil || strings.Contains(string(data), "private-value") || strings.Contains(string(data), "private-runner-error") {
				t.Fatalf("encode=%v", err)
			}
			var restored Report
			if err := json.Unmarshal(data, &restored); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestInvalidRuntimeEnvironmentDoesNotFallBack(t *testing.T) {
	sources, options, runner := analysisFixture(t)
	options.Command.Environment = map[string]string{"INVALID": "\x00"}
	if runtime.GOOS == "windows" {
		options.Command.Environment = nil // Missing required SYSTEMROOT.
	}
	if _, err := Resolve(t.Context(), sources, options); err == nil || runner.calls != 0 {
		t.Fatalf("invalid environment was executed or treated as fallback: %v", err)
	}
}

func TestStaticProjectRuntimePropertyRemainsUnmodeled(t *testing.T) {
	sources := fstest.MapFS{
		"pom.xml":           {Data: []byte(sourcePOM)},
		".mvn/maven.config": {Data: []byte("-Djava.io.tmpdir=/project/runtime\n")},
	}
	report, err := Resolve(t.Context(), sources, Options{})
	if err != nil || report.Result.Status != inventory.StatusPartial || report.Result.Document.Resolution.Maven.Environment.Properties["java.io.tmpdir"] != "" {
		t.Fatalf("runtime property treated as a modeled static fact: %v", err)
	}
}

func TestProjectConfigurationAndExplicitPrecedence(t *testing.T) {
	sources := fstest.MapFS{
		"pom.xml":           {Data: []byte(`<project><groupId>example</groupId><artifactId>root</artifactId><version>${revision}</version></project>`)},
		".mvn/maven.config": {Data: []byte("# one argument per line\n-Drevision=2\n-Ptest\n")},
	}
	report, err := Resolve(t.Context(), sources, Options{Resolve: maven.ResolveOptions{Environment: inventory.MavenEnvironment{Properties: map[string]string{"revision": "3"}}}})
	if err != nil || report.Result.Document.ProjectComponents[0].Version != "3" || len(report.ProjectConfiguration) != 1 || !report.ProjectConfiguration[0].Applied {
		t.Fatalf("project configuration=%v %+v", err, report)
	}
	sources[".mvn/jvm.config"] = &fstest.MapFile{Data: []byte("-Drevision=99")}
	report, err = Resolve(t.Context(), sources, Options{})
	if err != nil || report.Result.Status != inventory.StatusPartial || report.Result.Document.ProjectComponents[0].Version != "2" {
		t.Fatalf("unmodeled JVM=%v", err)
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), ReportSchema, "unknown-schema", 1))
	if json.Unmarshal(data, &report) == nil {
		t.Fatal("unknown report schema accepted")
	}
}

func TestConfiguredAnalysisAndScopeRoundtrip(t *testing.T) {
	sources, options, _ := analysisFixture(t)
	options.Mode, options.AllowExecution, options.Command = Static, false, mavenexec.Options{}
	config := mavenconfig.Config{Resolve: options.Resolve}
	options.Resolve = maven.ResolveOptions{}
	report, err := Analyze(t.Context(), sources, config, options)
	if err != nil {
		t.Fatal(err)
	}
	report.Result, err = report.Result.ForScope(inventory.Scope{ExcludeDev: true, DirectOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := json.Marshal(report); err != nil {
		t.Fatal(err)
	}
}
