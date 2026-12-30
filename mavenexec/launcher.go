package mavenexec

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/inventory"
)

const (
	effectivePOMPlugin = "org.apache.maven.plugins:maven-help-plugin:3.5.1:effective-pom"
	mavenLauncher      = "org.codehaus.plexus.classworlds.launcher.Launcher"
	mavenCommandName   = "scago-maven"
	classworldsConfig  = "m2.conf"
	classworldsPattern = "plexus-classworlds-*.jar"
	versionArgument    = "--version"
	propertyArgument   = "-D"
	profilesArgument   = "-P"
)

var launcherVariables = []string{"MAVEN_ARGS", "MAVEN_OPTS", "MAVEN_PROJECTBASEDIR", "JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS"}
var reservedCommandProperties = []string{"user.home", "maven.home", "maven.repo.local", "maven.multiModuleProjectDirectory", "classworlds.conf", "maven.ext.class.path", "output", "outputFile", "outputType", "appendOutput", "includes", "excludes", "scope", "skip", "artifact", "verbose", "style.color"}

// Freeze inherited values once, using processkit's platform name normalization.
// Explicit overrides win; only the resulting fingerprint is published. Callers
// must keep the process environment stable while an analysis is in flight.
func commandEnvironment(overrides map[string]string) (map[string]string, error) {
	var inherited, explicit []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "=") {
			inherited = append(inherited, entry)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(overrides)) {
		explicit = append(explicit, name+"="+overrides[name])
	}
	base, err := processrunner.ParseEnvironment(inherited)
	if err != nil {
		return nil, fmt.Errorf(nativeInvalidOptions)
	}
	values, err := processrunner.ParseEnvironment(explicit)
	if err != nil || len(values) != len(overrides) {
		return nil, fmt.Errorf(nativeInvalidOptions)
	}
	maps.Copy(base, values)
	for _, key := range launcherVariables {
		base[key] = ""
	}
	return base, nil
}

func validateCommandEnvironment(options Options) error {
	if !filepath.IsAbs(options.MavenHome) || !filepath.IsAbs(options.JavaExecutable) {
		return fmt.Errorf(nativeInvalidOptions)
	}
	if !regularCommandFile(options.JavaExecutable) || !regularCommandFile(filepath.Join(options.MavenHome, "bin", classworldsConfig)) {
		return fmt.Errorf(nativeInvalidOptions)
	}
	jars, err := filepath.Glob(filepath.Join(options.MavenHome, "boot", classworldsPattern))
	if err != nil || len(jars) != 1 || !regularCommandFile(jars[0]) {
		return fmt.Errorf(nativeInvalidOptions)
	}
	environment := options.Resolve.Environment.Clone()
	environment.Profiles, environment.Properties = nil, nil
	if !reflect.DeepEqual(environment, inventory.MavenEnvironment{}) {
		return fmt.Errorf(nativeInvalidOptions)
	}
	for key, value := range options.Environment {
		if key == "" || strings.ContainsAny(key, "=\x00") || strings.ContainsRune(value, 0) {
			return fmt.Errorf(nativeInvalidOptions)
		}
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

func regularCommandFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}

func (workspace *commandWorkspace) invocation(options Options, entry string) processrunner.Invocation {
	jars, _ := filepath.Glob(filepath.Join(options.MavenHome, "boot", classworldsPattern)) // Validated before workspace allocation.
	arguments := []string{propertyArgument + "user.home=" + workspace.home, propertyArgument + "maven.home=" + options.MavenHome,
		propertyArgument + "maven.multiModuleProjectDirectory=" + workspace.multiModuleRoot(entry), propertyArgument + "classworlds.conf=" + filepath.Join(options.MavenHome, "bin", classworldsConfig),
		"-classpath", jars[0], mavenLauncher, "-B", "-ntp", "-s", filepath.Join(workspace.root, nativeSettingsFile), "-gs", filepath.Join(workspace.root, emptyGlobalFile),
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
	return processrunner.Invocation{Name: mavenCommandName, Binary: options.JavaExecutable, Args: arguments, Directory: filepath.Dir(filepath.Join(workspace.project, filepath.FromSlash(entry))),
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

func (workspace *commandWorkspace) command(ctx context.Context, options Options, entry, suffix string) (processrunner.Result, error) {
	invocation := workspace.invocation(options, entry)
	invocation.Args = append(invocation.Args, "-f", filepath.Join(workspace.project, filepath.FromSlash(entry)))
	keys := slices.Sorted(maps.Keys(options.Resolve.Environment.Properties))
	for _, key := range keys {
		invocation.Args = append(invocation.Args, propertyArgument+key+"="+options.Resolve.Environment.Properties[key])
	}
	if profiles := options.Resolve.Environment.Profiles; len(profiles) > 0 {
		invocation.Args = append(invocation.Args, profilesArgument+strings.Join(profiles, ","))
	}
	invocation.Args = append(invocation.Args, effectivePOMPlugin, dependencyTreePlugin,
		propertyArgument+"output="+filepath.Join(workspace.root, suffix+effectiveFileSuffix), propertyArgument+"outputType=json",
		propertyArgument+"outputFile=${project.file}"+suffix, propertyArgument+"appendOutput=false", propertyArgument+"verbose=false", propertyArgument+"skip=false",
		propertyArgument+"artifact=")
	return options.Runner.Run(ctx, invocation, processrunner.RunOptions{})
}
