package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenconfig"
	"github.com/winezer0/scago/mavenrepo"
)

const (
	centralURL                   = mavenconfig.CentralURL
	defaultScanTimeout           = 10 * time.Minute
	defaultRequestTimeout        = 30 * time.Second
	maxEnvironmentBytes          = 64 << 10
	flagMaxModels                = "max-models"
	flagMaxModelDepth            = "max-model-depth"
	flagMaxGraphDepth            = "max-graph-depth"
	flagMaxNodes                 = "max-nodes"
	flagMaxComponents            = "max-components"
	flagMaxEdges                 = "max-edges"
	flagMaxScenarioAttempts      = "max-scenario-attempts"
	flagMaxCompletedScenarios    = "max-completed-scenarios"
	flagMaxReadBytes             = "max-read-bytes"
	flagMaxRetainedMetadataBytes = "max-retained-metadata-bytes"
	flagMavenSettings            = "maven-settings"
	flagMavenGlobalSettings      = "maven-global-settings"
	flagMavenProjectSettings     = "maven-project-settings"
	flagMavenLocalRepository     = "maven-local-repository"
	flagMavenDiscoverHost        = "maven-discover-host"
	flagMavenOffline             = "maven-offline"
)

type repositories []string

func (r *repositories) String() string         { return strings.Join(*r, ",") }
func (r *repositories) Set(value string) error { *r = append(*r, value); return nil }

type remoteFlags struct {
	repositories                                               repositories
	environment                                                string
	timeout, requestTimeout                                    time.Duration
	projectRepositories                                        bool
	maxModels, maxModelDepth, maxGraphDepth                    int
	limits                                                     inventory.Limits
	exploration                                                inventory.MavenExplorationLimits
	metadataLimits                                             inventory.MavenMetadataLimits
	settings, globalSettings, projectSettings, localRepository string
	discoverHost, offline                                      bool
}

func bindRemoteFlags(flags *flag.FlagSet) *remoteFlags {
	options := &remoteFlags{}
	flags.Var(&options.repositories, "repo", "task repository URL; repeat for ordered routes; static mode replaces default Central, command mode uses native settings order")
	flags.StringVar(&options.environment, inventory.FlagMavenEnvironment, "", "explicit target JDK/OS/profiles/properties JSON file; host environment is not read")
	flags.DurationVar(&options.timeout, "timeout", defaultScanTimeout, "total analysis timeout")
	flags.DurationVar(&options.requestTimeout, "request-timeout", defaultRequestTimeout, "timeout per repository resource")
	flags.BoolVar(&options.projectRepositories, "allow-project-repositories", false, "also use repository URLs declared in project POMs")
	flags.StringVar(&options.settings, flagMavenSettings, "", "explicit user settings.xml; never discovered unless enabled")
	flags.StringVar(&options.globalSettings, flagMavenGlobalSettings, "", "explicit installation settings.xml")
	flags.StringVar(&options.projectSettings, flagMavenProjectSettings, "", "explicit project settings; host paths and credentials are ignored")
	flags.StringVar(&options.localRepository, flagMavenLocalRepository, "", "explicit read-only local Maven repository directory")
	flags.BoolVar(&options.discoverHost, flagMavenDiscoverHost, false, "opt into installation/user settings and default local repository discovery")
	flags.BoolVar(&options.offline, flagMavenOffline, false, "resolve only from explicit/discovered local sources and reactor")
	flags.IntVar(&options.maxModels, flagMaxModels, 0, "distinct source/POM admissions per analysis; 0 uses SDK default")
	flags.IntVar(&options.maxModelDepth, flagMaxModelDepth, 0, "parent/BOM construction and module hierarchy depth; 0 uses SDK default")
	flags.IntVar(&options.maxGraphDepth, flagMaxGraphDepth, 0, "dependency graph depth; 0 uses SDK default")
	flags.IntVar(&options.limits.Nodes, flagMaxNodes, 0, "node occurrences across all modules and conditions; 0 uses SDK default")
	flags.IntVar(&options.limits.Components, flagMaxComponents, 0, "distinct component identities including projects; 0 uses SDK default")
	flags.IntVar(&options.limits.Edges, flagMaxEdges, 0, "dependency and omitted declaration records across all graphs; 0 uses SDK default")
	flags.IntVar(&options.exploration.MaxAttempts, flagMaxScenarioAttempts, 0, "attempts per independent condition exploration; 0 uses SDK default")
	flags.IntVar(&options.exploration.MaxCompleted, flagMaxCompletedScenarios, 0, "completed scenarios per independent exploration; 0 uses SDK default")
	flags.Int64Var(&options.metadataLimits.MaxReadBytes, flagMaxReadBytes, 0, "cumulative metadata input bytes per analysis, including retries; 0 uses SDK default")
	flags.Int64Var(&options.metadataLimits.MaxRetainedBytes, flagMaxRetainedMetadataBytes, 0, "logical input bytes represented in task metadata stores; 0 uses SDK default")
	return options
}

// options delegates configuration and resource ownership to the SDK composition
// package. Host discovery is controlled only by the explicit discovery flag.
func (flags *remoteFlags) options(ctx context.Context, selectedMavenHome ...string) (maven.ResolveOptions, func() error, error) {
	options := maven.ResolveOptions{AllowProjectRepositories: flags.projectRepositories, MaxModels: flags.maxModels, MaxModelDepth: flags.maxModelDepth, MaxGraphDepth: flags.maxGraphDepth, Limits: flags.limits}
	options.Exploration = flags.exploration
	options.MetadataLimits = flags.metadataLimits
	if flags.timeout <= 0 || flags.requestTimeout <= 0 {
		return options, nil, fmt.Errorf("timeouts must be positive")
	}
	settings := mavenrepo.Settings{}
	for i, address := range flags.repositories {
		settings.Repositories = append(settings.Repositories, mavenrepo.Repository{ID: fmt.Sprintf("cli-%d", i+1), URL: address})
	}
	if err := settings.Validate(); err != nil {
		return options, nil, err
	}
	if flags.environment != "" {
		environment, err := readEnvironment(flags.environment)
		if err != nil {
			return options, nil, err
		}
		options.Environment = environment
	}
	options.Repository = maven.Repository{Settings: settings, Offline: flags.offline, AttemptTimeout: flags.requestTimeout}
	var mavenHome string
	if len(selectedMavenHome) > 0 {
		mavenHome = selectedMavenHome[0]
	}
	session, err := mavenconfig.Prepare(ctx, mavenconfig.Config{
		Resolve: options, UserSettings: flags.settings, GlobalSettings: flags.globalSettings, ProjectSettings: flags.projectSettings, LocalRepository: flags.localRepository, DiscoverHost: flags.discoverHost,
		MavenHome: mavenHome,
	})
	if err != nil {
		return options, nil, err
	}
	return session.Options, session.Close, nil
}

func readEnvironment(filename string) (inventory.MavenEnvironment, error) {
	var environment inventory.MavenEnvironment
	file, err := os.Open(filename)
	if err != nil {
		return environment, err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, maxEnvironmentBytes+1))
	closeErr := file.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return environment, err
	}
	if len(data) > maxEnvironmentBytes {
		return environment, fmt.Errorf("Maven environment exceeds byte limit")
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' {
		return environment, fmt.Errorf("Maven environment must contain one JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&environment); err != nil {
		return environment, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return environment, fmt.Errorf("Maven environment must contain one JSON object")
	}
	return environment, nil
}
