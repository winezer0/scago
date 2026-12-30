package mavenexec

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"time"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/internal/mavenlaunch"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
)

const (
	nativePolicy            = "scago-maven-command/v3"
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
// Custom runners must honor Invocation.Stdout/Stderr and finish their writes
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
	// MaxTreeBytes bounds combined selected and detailed tree input per entry;
	// zero uses 64 MiB. MaxTreeDepth bounds each native tree (zero uses 256).
	MaxTreeBytes int64
	MaxTreeDepth int
}

// Resolve executes fixed inspection goals in a private copy and returns a command
// result, never a static fallback or a mixture of target hypotheses. Explicit local
// artifacts seed a private writable repository. Partial native outputs survive
// command failure/own timeout; caller cancellation returns its context error.
// Invalid configuration or workspace preparation returns sanitized errors. All
// temporary resources are removed before return; cleanup failure is reported.
func Resolve(ctx context.Context, sources fs.FS, options Options) (result inventory.Result, err error) {
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if err = options.validate(sources); err != nil {
		return result, err
	}
	options.Environment, err = commandEnvironment(options.Environment)
	if err != nil {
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
	if resolve.Settings != nil {
		if err := resolve.Settings.Validate(); err != nil {
			return err
		}
	}
	return resolve.Repository.Settings.Validate()
}
