package mavenexec

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/internal/mavenlaunch"
	"github.com/winezer0/scago/inventory"
)

const (
	effectivePOMPlugin = "org.apache.maven.plugins:maven-help-plugin:3.5.1:effective-pom"
	mavenCommandName   = "scago-maven"
	versionArgument    = "--version"
	propertyArgument   = "-D"
	profilesArgument   = "-P"
)

var launcherVariables = []string{mavenlaunch.ArgsVariable, mavenlaunch.OptionsVariable, mavenlaunch.ProjectDirectoryVariable, mavenlaunch.BaseDirectoryVariable, mavenlaunch.SkipRCVariable, mavenlaunch.JavaToolOptionsVariable, "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS"}
var reservedCommandProperties = []string{"user.home", "maven.home", "maven.repo.local", "maven.multiModuleProjectDirectory", "classworlds.conf", "maven.ext.class.path", "output", "outputFile", "outputType", "appendOutput", "includes", "excludes", "scope", "skip", "artifact", "verbose", "style.color"}

// Freeze inherited values once, using processkit's platform name normalization.
// Explicit overrides win; only the resulting fingerprint is published. Callers
// must keep the process environment stable while an analysis is in flight.
func commandEnvironment(overrides map[string]string) (map[string]string, error) {
	base, err := mavenlaunch.Environment(overrides)
	if err != nil {
		return nil, fmt.Errorf(nativeInvalidOptions)
	}
	for _, key := range launcherVariables {
		base[key] = ""
	}
	return base, nil
}

func validateCommandEnvironment(options Options) error {
	environment := options.Resolve.Environment.Clone()
	environment.Profiles, environment.Properties = nil, nil
	if !reflect.DeepEqual(environment, inventory.MavenEnvironment{}) {
		return fmt.Errorf(nativeInvalidOptions)
	}
	for key, value := range options.Resolve.Environment.Properties {
		if key == "" || strings.ContainsAny(key, "=\x00") || strings.ContainsRune(value, 0) || slices.Contains(reservedCommandProperties, key) {
			return fmt.Errorf(nativeInvalidOptions)
		}
	}
	for _, profile := range options.Resolve.Environment.Profiles {
		if profile == "" || strings.ContainsAny(profile, ",\x00\r\n") {
			return fmt.Errorf(nativeInvalidOptions)
		}
	}
	return nil
}

func (workspace *commandWorkspace) invocation(options Options, entry string) processrunner.Invocation {
	arguments := []string{"-B", "-ntp", "-s", filepath.Join(workspace.root, nativeSettingsFile), "-gs", filepath.Join(workspace.root, emptyGlobalFile),
		propertyArgument + "maven.repo.local=" + workspace.repository, propertyArgument + "style.color=never"}
	environment := maps.Clone(options.Environment)
	if environment == nil {
		environment = map[string]string{}
	}
	for key := range environment {
		if slices.ContainsFunc(launcherVariables, func(value string) bool { return strings.EqualFold(key, value) }) {
			delete(environment, key)
		}
	}
	for _, key := range launcherVariables {
		environment[key] = ""
	}
	// Disable host RC files and implicit settings/cache discovery while preserving
	// the project's Maven/JVM configuration. The JVM parses this option itself;
	// Unix Maven's shell expansion of MAVEN_OPTS does not preserve quoted spaces.
	environment[mavenlaunch.SkipRCVariable] = "1"
	environment[mavenlaunch.BaseDirectoryVariable] = workspace.multiModuleRoot(entry)
	environment[mavenlaunch.JavaToolOptionsVariable] = `-Duser.home="` + workspace.home + `"`
	environment[mavenlaunch.HomeVariable], environment[mavenlaunch.UserProfileVariable] = workspace.home, workspace.home
	return processrunner.Invocation{Name: mavenCommandName, Binary: workspace.executable, Args: arguments, Directory: filepath.Dir(filepath.Join(workspace.project, filepath.FromSlash(entry))),
		Environment: environment, CaptureBytes: processrunner.DefaultCaptureBytes, LogBytes: processrunner.DefaultCaptureBytes, HideWindow: true}
}

func (workspace *commandWorkspace) multiModuleRoot(entry string) string {
	directory := filepath.Dir(filepath.Join(workspace.project, filepath.FromSlash(entry)))
	for candidate := directory; ; candidate = filepath.Dir(candidate) {
		if info, err := os.Stat(filepath.Join(candidate, ".mvn")); err == nil && info.IsDir() {
			return candidate
		}
		if candidate == workspace.project {
			return directory
		}
	}
}

type commandInspection struct {
	entry, suffix string
	paths         bool
}

func (workspace *commandWorkspace) command(ctx context.Context, options Options, inspection commandInspection) (processrunner.Result, error) {
	entry, suffix := inspection.entry, inspection.suffix
	invocation := workspace.invocation(options, entry)
	invocation.Args = append(invocation.Args, "-f", filepath.Join(workspace.project, filepath.FromSlash(entry)))
	keys := slices.Sorted(maps.Keys(options.Resolve.Environment.Properties))
	for _, key := range keys {
		invocation.Args = append(invocation.Args, propertyArgument+key+"="+options.Resolve.Environment.Properties[key])
	}
	if profiles := options.Resolve.Environment.Profiles; len(profiles) > 0 {
		invocation.Args = append(invocation.Args, profilesArgument+strings.Join(profiles, ","))
	}
	if inspection.paths {
		suffix += pathsFileSuffix
	} else {
		invocation.Args = append(invocation.Args, effectivePOMPlugin, propertyArgument+"output="+filepath.Join(workspace.root, suffix+effectiveFileSuffix))
	}
	invocation.Args = append(invocation.Args, dependencyTreePlugin, propertyArgument+"outputType=json",
		propertyArgument+"outputFile=${project.file}"+suffix, propertyArgument+"appendOutput=false", propertyArgument+"verbose="+strconv.FormatBool(inspection.paths), propertyArgument+"skip=false",
		propertyArgument+"artifact=")
	return runMaven(ctx, options.Runner, invocation)
}

func runMaven(ctx context.Context, runner processrunner.Runner, invocation processrunner.Invocation) (processrunner.Result, error) {
	prepared, err := mavenlaunch.Invocation(invocation)
	if err != nil {
		return processrunner.Result{}, err
	}
	return runner.Run(ctx, prepared, processrunner.RunOptions{})
}
