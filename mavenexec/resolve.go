package mavenexec

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"time"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/internal/mavenlaunch"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
)

const (
	nativePolicy            = "scago-maven-command/v4"
	nativeInvalidOptions    = "invalid Maven command configuration; check tool paths, supported options and project-repository consent"
	nativePreparationFailed = "Maven command workspace could not be prepared"
	nativeExecutionFailed   = "Maven command did not finish successfully; confirmed output was retained"
	nativeCoverageCode      = "mvn_command_coverage_unverified"
	nativeCoverageText      = "Native reactor membership, unfiltered dependency output or execution completion could not be verified."
	nativeInputCode         = "mvn_command_input_omitted"
	nativeInputText         = "A source path could not be copied; its effects remain unknown."
	nativeCleanupCode       = "mvn_command_cleanup_failed"
	nativeCleanupText       = "The private Maven command workspace could not be fully removed."
	nativeTimeout           = 10 * time.Minute
)

// Options configures an explicit native observation. Resolve supplies source
// identity, settings, routing, local snapshot, profiles/properties and graph limits.
// Static target JDK/OS facts and static-only exploration/model limits are rejected:
// Maven evaluates the actual JVM/environment. Project repositories require consent.
// MavenHome optionally selects an absolute distribution directory; otherwise
// MAVEN_HOME, M2_HOME and PATH are tried in order. JavaExecutable optionally
// selects an absolute JDK bin/java (symlinks allowed), from which JAVA_HOME is
// derived. Otherwise standard Maven chooses Java using JAVA_HOME/PATH. Invalid
// explicit tools fail without fallback. Runner defaults to processkit and owns
// cancellation/process cleanup; it receives platform-ready invocations.
// Custom runners must honor Invocation.ReplaceEnvironment and Stdout/Stderr and finish their writes
// before returning, as required by processrunner's output ownership contract.
// Environment overrides the execution host environment; inherited launcher injection variables
// are cleared. Command plugins/extensions execute trusted project code in a private
// source copy. Caller files, local repository and Runner remain caller-owned.
type Options struct {
	Resolve        maven.ResolveOptions
	MavenHome      string
	JavaExecutable string
	Environment    map[string]string
	Timeout        time.Duration
	Runner         processrunner.Runner
	// IsolatedEnvironment excludes host variables, including PATH/JAVA_HOME.
	// Environment must include runtime variables required by the selected tools.
	// False preserves the pre-existing low-level API's inheritance behavior.
	IsolatedEnvironment bool
	// JVMOptions explicitly supplies operator memory/trust-store options. Launcher
	// injection variables remain suppressed. Values are never published in clear.
	JVMOptions []string
	// HomeFiles explicitly supplies required files for private HOME. It remains
	// caller-owned/read-only and is never discovered from the host.
	HomeFiles fs.FS
	// WorkDirectory borrows a caller-owned, disposable source directory instead of
	// copying sources. It must be absolute, sources must be nil, and the directory
	// is leased exclusively until return. Maven may modify it; it is never deleted.
	WorkDirectory string
	// Cache replaces a temporary repository with a leased, namespaced persistent
	// cache. It cannot be combined with a read-only seed repository.
	Cache *RepositoryCache
	// ObserveResources receives final resource metrics after cleanup. It must not
	// panic; paths, credentials and environment values are intentionally omitted.
	ObserveResources func(ResourceObservation)
	// MaxTreeBytes bounds combined selected and detailed tree input per entry;
	// zero uses 64 MiB. MaxTreeDepth bounds each native tree (zero uses 256).
	MaxTreeBytes int64
	MaxTreeDepth int
}

// Resolve executes fixed inspection goals in a private or explicitly borrowed source and returns a command
// result, never a static fallback or a mixture of target hypotheses. Explicit local
// artifacts seed a private writable repository. Partial native outputs survive
// command failure/own timeout; caller cancellation returns its context error.
// Invalid configuration or workspace preparation returns sanitized errors. All
// temporary resources are removed before return; borrowed source/cache remain
// caller-owned. Cleanup failure is reported. For strategy selection and separate
// attempts, use mavenanalysis rather than implementing fallback here.
func Resolve(ctx context.Context, sources fs.FS, options Options) (result inventory.Result, err error) {
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if sources, err = directorySources(sources, options.WorkDirectory); err != nil {
		return result, err
	}
	if closer, ok := sources.(*directorySource); ok {
		defer closer.Close()
	}
	if err = options.validate(sources); err != nil {
		return result, err
	}
	options.Environment, err = executionEnvironment(options)
	if err != nil {
		return result, err
	}
	if err = processrunner.ValidateEnvironment(options.Environment, true); err != nil {
		return result, err
	}
	javaHome, err := mavenlaunch.JavaHome(options.JavaExecutable)
	if err != nil {
		return result, err
	}
	if javaHome != "" {
		options.Environment[mavenlaunch.JavaHomeVariable] = javaHome
	}
	if options.Timeout == 0 {
		options.Timeout = nativeTimeout
	}
	if options.MaxTreeBytes == 0 {
		options.MaxTreeBytes = defaultTreeBytes
	}
	if options.MaxTreeDepth == 0 {
		options.MaxTreeDepth = defaultTreeDepth
	}
	options.MaxTreeDepth = min(options.MaxTreeDepth, defaultTreeDepth)
	workspace, err := newCommandWorkspace(ctx, sources, options)
	if err != nil {
		return result, err
	}
	if options.ObserveResources != nil {
		defer func() { options.ObserveResources(workspace.metrics) }()
	}
	defer func() {
		if cleanupErr := workspace.close(); cleanupErr != nil {
			if err != nil {
				err = errors.Join(err, fmt.Errorf(nativePreparationFailed))
				return
			}
			result.Document.Diagnostics = append(result.Document.Diagnostics, treeDiagnostic(nativeCleanupCode, nativeCleanupText, ""))
			result, err = result.Normalize()
		}
	}()
	if options.Runner == nil {
		options.Runner = processrunner.ProcessRunner{}
	}
	commandCtx, cancel := context.WithTimeout(ctx, options.Timeout)
	defer cancel()
	result, err = workspace.resolve(ctx, commandCtx, options)
	if ctx.Err() != nil {
		return inventory.Result{}, ctx.Err()
	}
	if err == nil && options.WorkDirectory != "" {
		after, checkErr := sourceSnapshot(ctx, sources, workspace.outputSuffixes...)
		workspace.metrics.SourceVerified = checkErr == nil
		workspace.metrics.SourceChanged = checkErr == nil && !maps.Equal(after, workspace.sources)
		if checkErr != nil || workspace.metrics.SourceChanged {
			result.Document.Diagnostics = append(result.Document.Diagnostics, treeDiagnostic("mvn_command_source_changed", "The borrowed source changed or could not be rechecked; its initial snapshot does not prove an unchanged command input.", ""))
			result, err = result.Normalize()
		}
	}
	return result, err
}

func (options Options) validate(sources fs.FS) error {
	resolve := options.Resolve
	if !validCommandPath(defaultCommandPath(resolve.Path)) || resolve.Workspace && resolve.Path != "" && resolve.Path != "." {
		return fmt.Errorf(nativeInvalidOptions)
	}
	if sources == nil || options.Timeout < 0 || options.MaxTreeBytes < 0 || options.MaxTreeBytes == math.MaxInt64 || options.MaxTreeDepth < 0 || resolve.MaxBytes < 0 || resolve.MaxDepth < 0 || !resolve.AllowProjectRepositories {
		return fmt.Errorf(nativeInvalidOptions)
	}
	if resolve.Limits.Components < 0 || resolve.Limits.Nodes < 0 || resolve.Limits.Edges < 0 || resolve.MaxModels != 0 || resolve.MaxModelDepth != 0 || resolve.MaxGraphDepth != 0 || resolve.Exploration != (inventory.MavenExplorationLimits{}) || resolve.MetadataLimits != (inventory.MavenMetadataLimits{}) {
		return fmt.Errorf(nativeInvalidOptions)
	}
	if err := validateCommandEnvironment(options); err != nil {
		return err
	}
	if err := validateResources(options); err != nil {
		return err
	}
	if resolve.Settings != nil {
		if err := resolve.Settings.Validate(); err != nil {
			return err
		}
	}
	return resolve.Repository.Settings.Validate()
}

// ErrToolsUnavailable distinguishes failed implicit discovery from invalid
// explicit tool paths. Only the former is eligible for automatic static choice.
var ErrToolsUnavailable = errors.New("Maven tools are unavailable")

// Check validates command configuration and tool discovery without creating a
// workspace or running project code. Static-only options must be removed by a
// policy decision, never silently dropped before execution.
func Check(sources fs.FS, options Options) error {
	if err := ValidateOptions(sources, options); err != nil {
		return err
	}
	environment, err := executionEnvironment(options)
	if err != nil {
		return err
	}
	if _, err = mavenlaunch.FindMaven(options.MavenHome, environment); err != nil {
		if options.MavenHome == "" {
			return ErrToolsUnavailable
		}
		return err
	}
	return processrunner.ValidateEnvironment(environment, true)
}

// ValidateOptions checks explicit configuration without implicit tool discovery,
// process execution or resource creation. It never converts invalid explicit
// tools into an automatic fallback decision.
func ValidateOptions(sources fs.FS, options Options) error {
	if options.WorkDirectory != "" {
		if sources != nil {
			return fmt.Errorf(nativeInvalidOptions)
		}
		info, err := os.Stat(options.WorkDirectory)
		if err != nil || !info.IsDir() {
			return fmt.Errorf(nativeInvalidOptions)
		}
		sources = os.DirFS(options.WorkDirectory)
	}
	if err := options.validate(sources); err != nil {
		return err
	}
	environment, err := executionEnvironment(options)
	if err != nil {
		return err
	}
	if _, err = mavenlaunch.JavaHome(options.JavaExecutable); err != nil {
		return err
	}
	if options.MavenHome != "" {
		if _, err = mavenlaunch.FindMaven(options.MavenHome, environment); err != nil {
			return err
		}
	}
	return nil
}
