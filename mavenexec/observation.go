package mavenexec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
)

const nativeSelectionReason = "native_reactor_observation"
const nativeVersionPrefix = "Apache Maven "
const nativeJavaPrefix = "Java version: "
const nativeOSPattern = `OS name: "([^"]*)", version: "([^"]*)", arch: "([^"]*)"`
const nativeMetadataCode = "mvn_command_metadata_incomplete"
const nativeMetadataText = "Maven reported missing or invalid dependency metadata, or its bounded log was truncated; dependency closure remains unverified."
const nativeMissingPOMPrefix = "[WARNING] The POM for "
const nativeMissingDescriptorPrefix = "[WARNING] Failed to read artifact descriptor for "

func (workspace *commandWorkspace) resolve(ctx, commandCtx context.Context, options Options) (inventory.Result, error) {
	probe := workspace.invocation(options, maven.DefaultPath)
	probe.Directory = workspace.project
	probe.Args = append(probe.Args, versionArgument)
	version, versionErr := runMaven(commandCtx, options.Runner, probe)
	command := commandContext(options, workspace.executable, version.stdout)
	origin, resolution, err := workspace.context(options, command)
	if err != nil {
		return inventory.Result{}, err
	}
	entries, analysis, diagnostics, err := workspace.discover(ctx, options, origin, command)
	if err != nil {
		return inventory.Result{}, err
	}
	document := inventory.Document{Origin: origin, Source: inventory.SourceGenerated, Resolution: resolution, Analysis: analysis, Diagnostics: append(diagnostics, workspace.diagnostics...)}
	var executionErr error
	if versionErr != nil || version.Truncated || version.State != processrunner.StateSuccess || command.MavenVersion == "" || command.JavaVersion == "" {
		document.Diagnostics = append(document.Diagnostics, treeDiagnostic(nativeCoverageCode, nativeCoverageText, ""))
	}
	for index, entry := range entries {
		if err := ctx.Err(); err != nil {
			return inventory.Result{}, err
		}
		suffix := fmt.Sprintf("%s%s-%d.json", treeFileSuffix, workspace.token, index)
		workspace.outputSuffixes = append(workspace.outputSuffixes, suffix)
		outcome, runErr := workspace.inspect(commandCtx, options, entry, suffix)
		if outcome.ExitCode != 0 || runErr != nil || outcome.State != processrunner.StateSuccess {
			command.ExitCode = outcome.ExitCode
			if command.ExitCode == 0 {
				command.ExitCode = -1
			}
		}
		observed, modules, complete, err := workspace.observe(ctx, observationOptions{options: options, entry: entry, suffix: suffix, origin: origin, limits: remainingTreeLimits(options.Resolve.Limits.Defaults(), document)})
		if err != nil {
			return inventory.Result{}, err
		}
		if runErr != nil || outcome.State != processrunner.StateSuccess || outcome.ExitCode != 0 {
			complete = false
			executionErr = fmt.Errorf(nativeExecutionFailed)
		}
		if outcome.metadataIncomplete {
			complete = false
			observed.Diagnostics = append(observed.Diagnostics, treeDiagnostic(nativeMetadataCode, nativeMetadataText, entry))
		}
		if !complete {
			observed.Diagnostics = append(observed.Diagnostics, treeDiagnostic(nativeCoverageCode, nativeCoverageText, entry))
		}
		appendNativeDocument(&document, observed)
		diagnosticStart := len(document.Diagnostics)
		if err := maven.ObserveTools(ctx, workspace.original, &document, maven.Options{Path: entry, Origin: origin, MaxBytes: options.Resolve.MaxBytes, MaxDepth: options.Resolve.MaxDepth}); err != nil {
			return inventory.Result{}, err
		}
		if slices.ContainsFunc(document.Diagnostics[diagnosticStart:], func(diagnostic inventory.Diagnostic) bool { return diagnostic.Incomplete() }) {
			complete = false
		}
		if analysis != nil {
			recordNativeProject(analysis, nativeProjectObservation{entry: entry, modules: modules, complete: complete, failed: runErr != nil || outcome.State != processrunner.StateSuccess || outcome.ExitCode != 0, fingerprint: resolution.Fingerprint})
		}
	}
	if len(entries) == 0 {
		document.Diagnostics = append(document.Diagnostics, treeDiagnostic(treeEmpty, treeEmptyText, ""))
	}
	return inventory.NewResult(document, inventory.Execution{Status: inventory.StatusComplete, Error: executionErr})
}

func incompleteNativeMetadata(outcome nativeCommandResult) bool {
	if outcome.Truncated {
		return true
	}
	for _, output := range [][]byte{outcome.stdout, outcome.stderr} {
		for _, line := range strings.Split(string(output), "\n") {
			if strings.Contains(line, nativeMissingPOMPrefix) || strings.Contains(line, nativeMissingDescriptorPrefix) {
				return true
			}
		}
	}
	return false
}

func commandContext(options Options, executable string, output []byte) *inventory.MavenCommandContext {
	command := &inventory.MavenCommandContext{Executable: executable, Plugin: dependencyTreePlugin, TimeoutNanos: int64(options.Timeout), MaxTreeBytes: options.MaxTreeBytes, MaxTreeDepth: options.MaxTreeDepth}
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if value, ok := strings.CutPrefix(line, nativeVersionPrefix); ok {
			command.MavenVersion = nativeVersionToken(value)
		}
		if value, ok := strings.CutPrefix(line, nativeJavaPrefix); ok {
			command.JavaVersion = nativeVersionToken(value)
		}
	}
	if match := regexp.MustCompile(nativeOSPattern).FindSubmatch(output); len(match) == 4 {
		command.OS = inventory.MavenOS{Name: string(match[1]), Version: string(match[2]), Arch: string(match[3])}
	}
	return command
}

func nativeVersionToken(value string) string {
	fields := strings.FieldsFunc(value, func(r rune) bool { return r == ' ' || r == ',' })
	if len(fields) == 0 || len(fields[0]) > 64 || fields[0][0] < '0' || fields[0][0] > '9' || strings.ContainsAny(fields[0], "\x00\r\n<>&\"") {
		return ""
	}
	return fields[0]
}

func (workspace *commandWorkspace) context(options Options, command *inventory.MavenCommandContext) (inventory.Origin, *inventory.ResolutionContext, error) {
	path := options.Resolve.Path
	if path == "" {
		path = maven.DefaultPath
	}
	if options.Resolve.Workspace {
		path = "."
	}
	if !validCommandPath(path) {
		return inventory.Origin{}, nil, fmt.Errorf(nativeInvalidOptions)
	}
	resolution := &inventory.ResolutionContext{Policy: nativePolicy, SourcePath: path, Limits: options.Resolve.Limits.Defaults(),
		Maven: &inventory.MavenResolutionContext{Mode: inventory.MavenModeCommand, Command: command, Workspace: options.Resolve.Workspace, AllowProjectRepositories: true, Offline: options.Resolve.Repository.Offline, HasLocalSource: options.Resolve.Repository.LocalRepository != nil || options.Cache != nil, HasRemoteSource: !options.Resolve.Repository.Offline}}
	resolution.Maven.Environment.Profiles = slices.Clone(options.Resolve.Environment.Profiles)
	resolution.Maven.PropertyNames = slices.Sorted(maps.Keys(options.Resolve.Environment.Properties))
	if settings := options.Resolve.Settings; settings != nil {
		resolution.Maven.Configuration = &inventory.MavenConfigurationContext{DiscoverHost: settings.DiscoverHost, LocalRepository: settings.LocalRepository, Sources: slices.Clone(settings.Sources)}
		if settings.Offline != nil && *settings.Offline {
			resolution.Maven.Offline, resolution.Maven.HasRemoteSource = true, false
		}
	}
	config, err := json.Marshal(struct {
		Context        *inventory.ResolutionContext
		Properties     map[string]string
		Environment    map[string]string
		Routing        any
		Settings       any
		Home           string
		Timeout        int64
		Bytes          int64
		Depth          int
		Isolated       bool
		JVMOptions     []string
		SourceMode     string
		CacheNamespace string
		HomeFiles      map[string]string
	}{resolution, options.Resolve.Environment.Properties, options.Environment, options.Resolve.Repository.Settings, options.Resolve.Settings, options.MavenHome, int64(options.Timeout), options.MaxTreeBytes, options.MaxTreeDepth, options.IsolatedEnvironment, options.JVMOptions, workspace.metrics.SourceMode, workspace.metrics.RepositoryNamespace, workspace.homeSources})
	if err != nil {
		return inventory.Origin{}, nil, fmt.Errorf(nativeInvalidOptions)
	}
	resolution.Fingerprint = nativeDigest(config)
	snapshot, err := json.Marshal(workspace.sources)
	if err != nil {
		return inventory.Origin{}, nil, fmt.Errorf(nativePreparationFailed)
	}
	origin := options.Resolve.Origin
	if origin.Kind == "" {
		origin.Kind = inventory.OriginAnalyzer
	}
	if origin.AnalyzerID == "" {
		origin.AnalyzerID = maven.AnalyzerID
	}
	if origin.InputSnapshot == "" {
		origin.InputSnapshot = nativeDigest(snapshot)
	}
	if origin.ConfigFingerprint == "" {
		origin.ConfigFingerprint = resolution.Fingerprint
	}
	workspace.metrics.InputSnapshot = origin.InputSnapshot
	workspace.metrics.ConfigurationDigests = map[string]string{}
	for name, digest := range workspace.sources {
		if pathpkg.Base(pathpkg.Dir(name)) == ".mvn" {
			workspace.metrics.ConfigurationDigests[name] = digest
		}
	}
	return origin, resolution, nil
}

func (workspace *commandWorkspace) discover(ctx context.Context, options Options, origin inventory.Origin, command *inventory.MavenCommandContext) ([]string, *inventory.Analysis, []inventory.Diagnostic, error) {
	if !options.Resolve.Workspace {
		return []string{defaultCommandPath(options.Resolve.Path)}, nil, nil, nil
	}
	discoveryOptions := options.Resolve
	discoveryOptions.Origin = origin
	discoveryOptions.Environment.JDK, discoveryOptions.Environment.OS = command.JavaVersion, command.OS
	root, err := os.OpenRoot(workspace.project)
	if err != nil {
		return nil, nil, nil, fmt.Errorf(nativePreparationFailed)
	}
	discovery, discoveryErr := maven.DiscoverWorkspace(ctx, root.FS(), discoveryOptions)
	closeErr := root.Close()
	if discoveryErr != nil || closeErr != nil {
		return nil, nil, nil, fmt.Errorf(nativePreparationFailed)
	}
	analysis := &inventory.Analysis{Mode: inventory.AnalysisWorkspace, Root: ".", DiscoveryComplete: discovery.Complete, Inputs: discovery.Inputs}
	return discovery.Entries, analysis, discovery.Diagnostics, nil
}

type nativeProjectObservation struct {
	entry            string
	modules          []string
	complete, failed bool
	fingerprint      string
}

func recordNativeProject(analysis *inventory.Analysis, observation nativeProjectObservation) {
	entry, modules, complete, fingerprint := observation.entry, observation.modules, observation.complete, observation.fingerprint
	status := inventory.StatusPartial
	if complete {
		status = inventory.StatusComplete
	}
	if observation.failed && len(modules) == 0 {
		status = inventory.StatusFailed
	}
	analysis.Projects = append(analysis.Projects, inventory.ProjectAnalysis{Entry: entry, Status: status, Modules: slices.Clone(modules), SelectionComplete: complete})
	for _, module := range modules {
		if !slices.ContainsFunc(analysis.Inputs, func(input inventory.AnalysisInput) bool { return input.Path == module }) {
			analysis.Inputs = append(analysis.Inputs, inventory.AnalysisInput{Path: module, Role: inventory.InputModule, Reason: nativeSelectionReason})
		}
	}
	for i := range analysis.Inputs {
		input := &analysis.Inputs[i]
		if input.Role == inventory.InputExcluded {
			continue
		}
		selection := inventory.InputSelection{Entry: entry, Reason: nativeSelectionReason, State: inventory.SelectionUnexplored}
		if complete {
			selection.State, selection.Conditions = inventory.SelectionInactive, []string{fingerprint}
		}
		if slices.Contains(modules, input.Path) {
			if input.Role == inventory.InputUnselected {
				input.Role = inventory.InputModule
			}
			selection.State, selection.Conditions = inventory.SelectionActive, []string{fingerprint}
		}
		input.Selections = append(input.Selections, selection)
	}
}

func defaultCommandPath(name string) string {
	if name == "" {
		return maven.DefaultPath
	}
	return name
}
func validCommandPath(name string) bool {
	return fs.ValidPath(name) && !strings.ContainsAny(name, "\\:")
}
func nativeDigest(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func appendNativeDocument(to *inventory.Document, from inventory.Document) {
	to.Graphs = append(to.Graphs, from.Graphs...)
	to.ProjectComponents = append(to.ProjectComponents, from.ProjectComponents...)
	to.Components = append(to.Components, from.Components...)
	to.Nodes = append(to.Nodes, from.Nodes...)
	to.Relations = append(to.Relations, from.Relations...)
	to.Decisions = append(to.Decisions, from.Decisions...)
	to.Diagnostics = append(to.Diagnostics, from.Diagnostics...)
}

func readCommandFile(root *os.Root, name string, maximum int64) ([]byte, error) {
	file, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	info, statErr := file.Stat()
	if statErr != nil || !info.Mode().IsRegular() {
		return nil, errors.Join(fmt.Errorf(effectiveInvalid), file.Close())
	}
	data, readErr := io.ReadAll(io.LimitReader(file, maximum+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		return data, fmt.Errorf(effectiveInvalid)
	}
	if int64(len(data)) > maximum {
		return data, errTreeLimit
	}
	return data, nil
}
