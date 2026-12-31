package mavenexec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenrepo"
)

const commandRootPOM = `<project><groupId>test</groupId><artifactId>root</artifactId><version>1</version><packaging>pom</packaging><modules><module>child</module></modules><profiles><profile><id>optional</id><modules><module>inactive</module></modules></profile></profiles></project>`
const commandChildPOM = `<project><groupId>test</groupId><artifactId>child</artifactId><version>1</version></project>`
const commandInactivePOM = `<project><groupId>test</groupId><artifactId>inactive</artifactId><version>1</version></project>`
const commandVersionOutput = "Apache Maven 3.9.9 (revision)\nJava version: 21.0.7, vendor: test\nOS name: \"windows 11\", version: \"10.0\", arch: \"amd64\", family: \"windows\"\n"

type fixtureCommandRunner struct {
	calls                                    int
	failDirectory                            string
	t                                        *testing.T
	paths                                    []string
	fail, missing, filtered, timeout, cancel bool
	cancelTask                               context.CancelFunc
	configuration                            string
	children                                 string
	pathChildren                             string
	missingPaths, failPaths                  bool
}

func (runner *fixtureCommandRunner) Run(ctx context.Context, invocation processrunner.Invocation, _ processrunner.RunOptions) (processrunner.Result, error) {
	runner.t.Helper()
	runner.calls++
	temporary := invocation.Environment["TEMP"]
	if temporary == "" || temporary != invocation.Environment["TMP"] || temporary != invocation.Environment["TMPDIR"] || filepath.Dir(temporary) != filepath.Dir(invocation.Environment["HOME"]) {
		runner.t.Fatal("temporary directory is not private to the command workspace")
	}
	if info, err := os.Stat(temporary); err != nil || !info.IsDir() {
		runner.t.Fatal("private temporary directory is unavailable")
	}
	invocation.Args = commandArguments(runner.t, invocation)
	if invocation.Args[len(invocation.Args)-1] == versionArgument {
		if invocation.Stdout != nil {
			if _, err := io.WriteString(invocation.Stdout, commandVersionOutput); err != nil {
				return processrunner.Result{}, err
			}
		}
		return processrunner.Result{Snapshot: processrunner.Snapshot{State: processrunner.StateSuccess}, Output: []byte(commandVersionOutput)}, nil
	}
	if invocation.Binary == "" || !invocation.HideWindow || invocation.Environment["MAVEN_OPTS"] != "" || !strings.HasPrefix(invocation.Environment["JAVA_TOOL_OPTIONS"], "-Duser.home=") {
		runner.t.Fatal("uncontrolled launcher")
	}
	for _, argument := range invocation.Args {
		if strings.HasPrefix(argument, propertyArgument+"maven.repo.local=") {
			runner.paths = append(runner.paths, strings.TrimPrefix(argument, propertyArgument+"maven.repo.local="))
		}
	}
	entry := invocation.Directory
	paths := slices.Contains(invocation.Args, propertyArgument+"verbose=true")
	if paths && runner.failPaths {
		return processrunner.Result{Snapshot: processrunner.Snapshot{State: processrunner.StateFailed, ExitCode: 1}}, errors.New("path observation failed")
	}
	if filepath.Base(entry) == runner.failDirectory {
		return processrunner.Result{Snapshot: processrunner.Snapshot{State: processrunner.StateFailed, ExitCode: 1}}, errors.New("private failure")
	}
	var output, suffix string
	for _, argument := range invocation.Args {
		if value, ok := strings.CutPrefix(argument, propertyArgument+"output="); ok {
			output = value
		}
		if value, ok := strings.CutPrefix(argument, propertyArgument+"outputFile=${project.file}"); ok {
			suffix = value
		}
	}
	if (!paths && output == "") || suffix == "" {
		runner.t.Fatal("missing native output parameters")
	}
	if paths && runner.missingPaths {
		return processrunner.Result{Snapshot: processrunner.Snapshot{State: processrunner.StateSuccess}}, nil
	}
	modules := []string{"pom.xml", "child/pom.xml"}
	if slices.Contains(invocation.Args, profilesArgument+"optional") {
		modules = append(modules, "inactive/pom.xml")
	}
	var models strings.Builder
	models.WriteString("<projects>")
	for i, module := range modules {
		name := "root"
		if module != "pom.xml" {
			name = strings.Split(module, "/")[0]
		}
		configuration := runner.configuration
		if runner.filtered {
			configuration = "<build><plugins><plugin><artifactId>maven-dependency-plugin</artifactId><configuration><scope>compile</scope></configuration></plugin></plugins></build>"
		}
		fmt.Fprintf(&models, "<project><groupId>test</groupId><artifactId>%s</artifactId><version>1</version>%s</project>", name, configuration)
		if runner.missing && i == len(modules)-1 {
			continue
		}
		children := runner.children
		if paths && runner.pathChildren != "" {
			children = runner.pathChildren
		}
		if children == "" {
			children = `[{"groupId":"test","artifactId":"library","version":"2","type":"jar","scope":"compile","optional":"false"}]`
		}
		tree := fmt.Sprintf(`{"groupId":"test","artifactId":%q,"version":"1","type":"pom","children":%s}`, name, children)
		if err := os.WriteFile(filepath.Join(entry, filepath.FromSlash(module))+suffix, []byte(tree), 0600); err != nil {
			return processrunner.Result{}, err
		}
	}
	models.WriteString("</projects>")
	if output != "" {
		if err := os.WriteFile(output, []byte(models.String()), 0600); err != nil {
			return processrunner.Result{}, err
		}
	}
	if runner.cancel {
		runner.cancelTask()
		<-ctx.Done()
		return processrunner.Result{}, ctx.Err()
	}
	if runner.timeout {
		<-ctx.Done()
		return processrunner.Result{Snapshot: processrunner.Snapshot{State: processrunner.StateTimedOut}}, ctx.Err()
	}
	if runner.fail {
		return processrunner.Result{Snapshot: processrunner.Snapshot{State: processrunner.StateFailed, ExitCode: 1}}, errors.New("raw-secret-log")
	}
	return processrunner.Result{Snapshot: processrunner.Snapshot{State: processrunner.StateSuccess}}, nil
}

func nativeFixture(t *testing.T) (fstest.MapFS, Options, *fixtureCommandRunner) {
	t.Helper()
	distribution := t.TempDir()
	for _, name := range []string{"bin/mvn", "bin/mvn.cmd", "jdk/bin/java", "jdk/bin/java.exe"} {
		absolute := filepath.Join(distribution, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	sources := fstest.MapFS{"pom.xml": {Data: []byte(commandRootPOM)}, "child/pom.xml": {Data: []byte(commandChildPOM)}, "inactive/pom.xml": {Data: []byte(commandInactivePOM)}}
	runner := &fixtureCommandRunner{t: t}
	java := filepath.Join(distribution, "jdk", "bin", "java")
	if runtime.GOOS == "windows" {
		java += ".exe"
	}
	options := Options{MavenHome: distribution, JavaExecutable: java, Runner: runner, Resolve: maven.ResolveOptions{AllowProjectRepositories: true, Workspace: true, Options: maven.Options{Path: "."}}}
	return sources, options, runner
}

func TestResolveCommandOwnershipPersistenceAndReproducibility(t *testing.T) {
	sources, options, runner := nativeFixture(t)
	first, err := Resolve(context.Background(), sources, options)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Resolve(context.Background(), sources, options)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(second)
	if string(a) != string(b) {
		t.Fatal("private paths/namespaces changed result identity")
	}
	if first.Status != inventory.StatusComplete || len(first.Document.Graphs) != 2 || len(first.Document.Components) != 1 || first.Document.Resolution.Maven.Mode != inventory.MavenModeCommand {
		t.Fatalf("result=%+v diagnostics=%+v", first, first.AllDiagnostics())
	}
	if first.Document.Resolution.Maven.Command.JavaVersion != "21.0.7" || first.Document.Resolution.Maven.Environment.JDK != "" {
		t.Fatal("actual command facts confused with static target")
	}
	var restored inventory.Result
	if err = json.Unmarshal(a, &restored); err != nil || restored.Validate() != nil {
		t.Fatalf("roundtrip=%v", err)
	}
	for _, graph := range restored.Document.Graphs {
		if graph.Entry != "pom.xml" || graph.Module != "pom.xml" && graph.Module != "child/pom.xml" {
			t.Fatalf("unproven module: %+v", graph)
		}
	}
	for _, input := range restored.Document.Analysis.Inputs {
		if input.Path == "inactive/pom.xml" && (len(input.Selections) != 1 || input.Selections[0].State != inventory.SelectionInactive) {
			t.Fatalf("inactive module independently executed: %+v", input)
		}
	}
	for _, directory := range runner.paths {
		if _, err := os.Stat(directory); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("private workspace retained")
		}
	}
	if string(sources["pom.xml"].Data) != commandRootPOM {
		t.Fatal("source changed")
	}
	view, err := restored.ForScope(inventory.Scope{DirectOnly: true})
	if err != nil || len(view.Document.Components) != 1 {
		t.Fatalf("scope=%v", err)
	}
}

func TestCommandPartialOutputSurvivesNativeFailures(t *testing.T) {
	for _, kind := range []string{"failure", "missing", "filtered", "timeout", "unsupported settings"} {
		t.Run(kind, func(t *testing.T) {
			sources, options, runner := nativeFixture(t)
			runner.fail, runner.missing, runner.filtered, runner.timeout = kind == "failure", kind == "missing", kind == "filtered", kind == "timeout"
			if kind == "timeout" {
				options.Timeout = 20 * time.Millisecond
			}
			if kind == "unsupported settings" {
				options.Resolve.Settings = &mavenrepo.SettingsDocument{Unsupported: []string{"pluginGroups"}}
			}
			result, err := Resolve(context.Background(), sources, options)
			if err != nil || result.Status != inventory.StatusPartial || len(result.Document.Components) != 1 {
				t.Fatalf("error=%v status=%s diagnostics=%+v", err, result.Status, result.AllDiagnostics())
			}
			data, err := json.Marshal(result)
			if err != nil || strings.Contains(string(data), "raw-secret-log") {
				t.Fatal("native secret log disclosed")
			}
		})
	}
}

func TestCommandExplicitProfilesAndCancellation(t *testing.T) {
	sources, options, runner := nativeFixture(t)
	options.Resolve.Environment.Profiles = []string{"optional"}
	result, err := Resolve(context.Background(), sources, options)
	if err != nil || result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 3 {
		t.Fatalf("activation=%v %s %+v", err, result.Status, result.AllDiagnostics())
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runner.cancel, runner.cancelTask = true, cancel
	if _, err = Resolve(ctx, sources, options); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
}

func TestCommandRejectsUnsupportedConfiguration(t *testing.T) {
	for _, name := range []string{"target", "home", "consent", "limit", "property", "path", "environment", "overflow"} {
		t.Run(name, func(t *testing.T) {
			sources, options, _ := nativeFixture(t)
			switch name {
			case "target":
				options.Resolve.Environment.JDK = "17"
			case "home":
				options.MavenHome = "relative"
			case "consent":
				options.Resolve.AllowProjectRepositories = false
			case "limit":
				options.Resolve.MaxModels = 2
			case "overflow":
				options.MaxTreeBytes = math.MaxInt64
			case "property":
				options.Resolve.Environment.Properties = map[string]string{"maven.repo.local": "/host"}
			case "path":
				options.Resolve.Path = "../pom.xml"
			case "environment":
				options.Environment = map[string]string{"bad=key": "secret"}
			}
			if _, err := Resolve(context.Background(), sources, options); err == nil {
				t.Fatal("invalid command configuration accepted")
			}
		})
	}
	if !reflect.DeepEqual(commandContext(Options{}, "", []byte(commandVersionOutput)).OS, inventory.MavenOS{Name: "windows 11", Version: "10.0", Arch: "amd64"}) {
		t.Fatal("OS parsing")
	}
}

func TestCommandGraphLimitsNeverResetAtModuleBoundaries(t *testing.T) {
	for _, test := range []struct {
		name   string
		limits inventory.Limits
		bytes  int64
	}{
		{"nodes", inventory.Limits{Nodes: 2}, 0},
		{"components", inventory.Limits{Components: 2}, 0},
		{"relations", inventory.Limits{Edges: 1}, 0},
		{"tree bytes", inventory.Limits{}, 100},
	} {
		t.Run(test.name, func(t *testing.T) {
			sources, options, _ := nativeFixture(t)
			options.Resolve.Limits, options.MaxTreeBytes = test.limits, test.bytes
			result, err := Resolve(context.Background(), sources, options)
			if err != nil || result.Status != inventory.StatusPartial || len(result.Document.ProjectComponents) == 0 {
				t.Fatalf("limited native result: %v %s %+v", err, result.Status, result.AllDiagnostics())
			}
			limits := test.limits.Defaults()
			if len(result.Document.Nodes) > limits.Nodes || len(result.Document.Relations) > limits.Edges || len(result.Document.Components)+len(result.Document.ProjectComponents) > limits.Components {
				t.Fatal("global native graph limits reset")
			}
			if result.Document.Graphs[0].Module != "pom.xml" {
				t.Fatal("necessary entry graph was not prioritized")
			}
		})
	}
}

func TestCommandIndependentEntryFailureRetainsSuccessfulReactor(t *testing.T) {
	sources, options, runner := nativeFixture(t)
	sources["broken/pom.xml"] = &fstest.MapFile{Data: []byte(`<project><groupId>test</groupId><artifactId>broken</artifactId><version>1</version></project>`)}
	runner.failDirectory = "broken"
	result, err := Resolve(context.Background(), sources, options)
	if err != nil || result.Status != inventory.StatusPartial || len(result.Document.Components) != 1 || len(result.Document.Graphs) != 2 {
		t.Fatalf("native independent results=%v %s %+v", err, result.Status, result.AllDiagnostics())
	}
	projects := result.Document.Analysis.Projects
	if len(projects) != 2 || projects[0].Entry != "broken/pom.xml" || projects[0].Status != inventory.StatusFailed || projects[1].Entry != "pom.xml" || projects[1].Status != inventory.StatusComplete {
		t.Fatalf("entry outcomes=%+v", projects)
	}
}
