// Package mavenanalysis selects static or native Maven analysis without merging
// their graphs. Domain semantics remain in maven/mavenexec; resource and settings
// composition remains in mavenconfig. No tool execution is allowed by default.
package mavenanalysis

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"reflect"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenconfig"
	"github.com/winezer0/scago/mavenexec"
)

const (
	Static       = "static"
	Native       = "native"
	Auto         = "auto"
	ReportSchema = "scago-maven-analysis/1"
	FormatJSON   = "scago-maven-analysis-json"
)

// Options configures execution policy independently of dependency semantics.
// Command.Resolve must be zero: Resolve is the single source of domain options.
// InheritEnvironment opts into a frozen host environment. Otherwise Command's
// Environment is complete and must supply PATH/SystemRoot etc. as needed.
type Options struct {
	Resolve            maven.ResolveOptions
	Mode               string
	AllowExecution     bool
	InheritEnvironment bool
	Command            mavenexec.Options
}

// Attempt keeps each independent result. A native failure can be followed by a
// static result, but no native nodes/diagnostics are grafted into the static graph.
// Errors are returned normally; only sanitized outcomes are recorded here.
type Attempt struct {
	Mode      string                         `json:"mode"`
	Reason    string                         `json:"reason"`
	Result    *inventory.Result              `json:"result,omitempty"`
	Resources *mavenexec.ResourceObservation `json:"resources,omitempty"`
}

// Report is a separately versioned orchestration envelope. Result and each
// attempt remain standard inventory.Result values with their original schema.
// Existing inventory/SBOM formats continue to contain only the selected result.
type Report struct {
	SchemaVersion        string                `json:"schema_version"`
	RequestedMode        string                `json:"requested_mode"`
	AllowExecution       bool                  `json:"allow_execution"`
	InheritEnvironment   bool                  `json:"inherit_environment"`
	SelectedMode         string                `json:"selected_mode,omitempty"`
	Reason               string                `json:"reason"`
	ProjectConfiguration []ConfigurationSource `json:"project_configuration,omitempty"`
	Attempts             []Attempt             `json:"attempts,omitempty"`
	Result               inventory.Result      `json:"result"`
}

// Analyze composes explicit settings/resources through the same mavenconfig
// package used by CLI, then delegates to Resolve. Options.Resolve must be zero.
func Analyze(ctx context.Context, sources fs.FS, config mavenconfig.Config, options Options) (report Report, err error) {
	if !reflect.ValueOf(options.Resolve).IsZero() {
		return Report{}, fmt.Errorf("domain options must be supplied once through configuration")
	}
	if config.MavenHome == "" {
		config.MavenHome = options.Command.MavenHome
	}
	session, err := mavenconfig.Prepare(ctx, config)
	if err != nil {
		return Report{}, err
	}
	defer func() { err = errors.Join(err, session.Close()) }()
	options.Resolve = session.Options
	return Resolve(ctx, sources, options)
}

// Resolve uses already composed domain options. Static is the default. Auto
// chooses native only with execution/repository consent, compatible target
// constraints and usable tools. It falls back only after an execution failure
// with no usable native graph. Cancellation, invalid explicit configuration and
// preparation failures are errors, never fallback triggers.
func Resolve(ctx context.Context, sources fs.FS, options Options) (report Report, err error) {
	if err = ctx.Err(); err != nil {
		return report, err
	}
	if options.Mode == "" {
		options.Mode = Static
	}
	report.SchemaVersion, report.RequestedMode = ReportSchema, options.Mode
	report.AllowExecution, report.InheritEnvironment = options.AllowExecution, options.InheritEnvironment
	if options.Mode != Static && options.Mode != Native && options.Mode != Auto {
		return report, fmt.Errorf("invalid Maven analysis mode")
	}
	if !reflect.ValueOf(options.Command.Resolve).IsZero() {
		return report, fmt.Errorf("command domain options must not duplicate analysis options")
	}
	commandSources := sources
	if options.Command.WorkDirectory != "" {
		if sources != nil {
			return report, fmt.Errorf("borrowed source directory requires nil sources")
		}
		root, openErr := os.OpenRoot(options.Command.WorkDirectory)
		if openErr != nil {
			return report, fmt.Errorf("Maven source directory could not be opened")
		}
		defer root.Close()
		sources = root.FS()
	}
	if sources == nil {
		return report, fmt.Errorf("Maven source snapshot is required")
	}
	if options.Mode == Static {
		if !reflect.ValueOf(options.Command).IsZero() || options.InheritEnvironment {
			return report, fmt.Errorf("command options require native or auto mode")
		}
		return staticResult(ctx, sources, options.Resolve, report, "static_requested")
	}
	command := options.Command
	command.IsolatedEnvironment = !options.InheritEnvironment
	command.Resolve = options.Resolve
	// Validate native-only configuration even when a later policy choice selects
	// static. Clear incompatible static fields only in this validation copy.
	validation := command
	validation.Resolve = nativeValidationOptions(options.Resolve)
	if err = mavenexec.ValidateOptions(commandSources, validation); err != nil {
		return report, err
	}
	reason := nativeIneligible(options)
	if reason != "" {
		if options.Mode == Native {
			return report, fmt.Errorf("native Maven execution is not eligible: %s", reason)
		}
		return staticResult(ctx, sources, options.Resolve, report, reason)
	}
	if err = mavenexec.Check(commandSources, command); err != nil {
		if options.Mode == Auto && errors.Is(err, mavenexec.ErrToolsUnavailable) {
			return staticResult(ctx, sources, options.Resolve, report, "tools_unavailable")
		}
		return report, err
	}
	var resources mavenexec.ResourceObservation
	observe := command.ObserveResources
	command.ObserveResources = func(value mavenexec.ResourceObservation) {
		resources = value
		resources.ConfigurationDigests = maps.Clone(value.ConfigurationDigests)
		if observe != nil {
			observe(value)
		}
	}
	native, err := mavenexec.Resolve(ctx, commandSources, command)
	if err != nil {
		return report, err
	}
	report.Attempts = append(report.Attempts, Attempt{Mode: Native, Reason: "native_executed", Result: &native, Resources: &resources})
	if options.Mode == Auto && fallbackEligible(native, resources) {
		fallback := options.Resolve
		fallback.Environment = fallback.Environment.Clone()
		// A static fallback targets observed command JVM/OS facts when available.
		// Missing observations stay unknown, allowing ordinary static exploration.
		if context := native.Document.Resolution; context != nil && context.Maven != nil && context.Maven.Command != nil {
			fallback.Environment.JDK = context.Maven.Command.JavaVersion
			fallback.Environment.OS = context.Maven.Command.OS
		}
		return staticResult(ctx, sources, fallback, report, "native_failed_without_graph")
	}
	report.SelectedMode, report.Reason, report.Result = Native, "native_result_retained", native
	report.Result, err = withSelection(report.Result, report)
	return report, err
}

func nativeIneligible(options Options) string {
	if !options.AllowExecution {
		return "execution_not_permitted"
	}
	if !options.Resolve.AllowProjectRepositories {
		return "project_repositories_not_permitted"
	}
	resolve := options.Resolve
	environment := resolve.Environment
	environment.Profiles, environment.Properties = nil, nil
	if !reflect.DeepEqual(environment, inventory.MavenEnvironment{}) || resolve.MaxModels != 0 || resolve.MaxModelDepth != 0 || resolve.MaxGraphDepth != 0 || resolve.Exploration != (inventory.MavenExplorationLimits{}) || resolve.MetadataLimits != (inventory.MavenMetadataLimits{}) {
		return "static_target_or_limits_requested"
	}
	return ""
}

func nativeValidationOptions(options maven.ResolveOptions) maven.ResolveOptions {
	options.Environment = inventory.MavenEnvironment{Profiles: options.Environment.Profiles, Properties: options.Environment.Properties}
	options.MaxModels, options.MaxModelDepth, options.MaxGraphDepth = 0, 0, 0
	options.Exploration, options.MetadataLimits = inventory.MavenExplorationLimits{}, inventory.MavenMetadataLimits{}
	// Consent is policy, validated separately from the command's configuration.
	options.AllowProjectRepositories = true
	return options
}

func fallbackEligible(result inventory.Result, resources mavenexec.ResourceObservation) bool {
	if len(result.Document.Graphs) != 0 || len(result.Document.Components) != 0 || len(result.Document.Declarations) != 0 {
		return false
	}
	if resources.SourceMode == "borrowed" && (!resources.SourceVerified || resources.SourceChanged) {
		return false
	}
	for _, issue := range result.AllDiagnostics() {
		if issue.Code == inventory.DiagnosticExecutionFailed {
			return true
		}
	}
	return false
}

func staticResult(ctx context.Context, sources fs.FS, options maven.ResolveOptions, report Report, reason string) (Report, error) {
	var issues []inventory.Diagnostic
	var err error
	options, report.ProjectConfiguration, issues, err = projectConfiguration(ctx, sources, options)
	if err != nil {
		return report, err
	}
	result, err := maven.Resolve(ctx, sources, options)
	if err != nil {
		return report, err
	}
	result.Document.Diagnostics = append(result.Document.Diagnostics, issues...)
	result, err = result.Normalize()
	if err != nil {
		return report, err
	}
	report.Attempts = append(report.Attempts, Attempt{Mode: Static, Reason: reason, Result: &result})
	report.SelectedMode, report.Reason, report.Result = Static, reason, result
	report.Result, err = withSelection(report.Result, report)
	return report, err
}

func withSelection(result inventory.Result, report Report) (inventory.Result, error) {
	// The default remains quiet for existing callers; the orchestration report
	// already records an explicitly requested static selection.
	if report.RequestedMode == Static && report.Reason == "static_requested" {
		return result.Normalize()
	}
	result.Diagnostics = append(result.Diagnostics, inventory.Diagnostic{Code: "mvn_analysis_selection", Message: fmt.Sprintf("Maven analysis requested %s; selected %s (%s).", report.RequestedMode, report.SelectedMode, report.Reason), Category: inventory.DiagnosticPolicy, CoverageImpact: inventory.CoverageNone})
	return result.Normalize()
}
