package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenrepo"
)

const (
	centralURL                   = "https://repo.maven.apache.org/maven2/"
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
)

type repositories []string

func (r *repositories) String() string         { return strings.Join(*r, ",") }
func (r *repositories) Set(value string) error { *r = append(*r, value); return nil }

type remoteFlags struct {
	repositories                            repositories
	environment                             string
	timeout, requestTimeout                 time.Duration
	projectRepositories                     bool
	maxModels, maxModelDepth, maxGraphDepth int
	limits                                  inventory.Limits
	exploration                             inventory.MavenExplorationLimits
	metadataLimits                          inventory.MavenMetadataLimits
}

func bindRemoteFlags(flags *flag.FlagSet) *remoteFlags {
	options := &remoteFlags{}
	flags.Var(&options.repositories, "repo", "Maven repository URL; repeat for ordered routes; replaces default Maven Central")
	flags.StringVar(&options.environment, inventory.FlagMavenEnvironment, "", "explicit target JDK/OS/profiles/properties JSON file; host environment is not read")
	flags.DurationVar(&options.timeout, "timeout", defaultScanTimeout, "total analysis timeout")
	flags.DurationVar(&options.requestTimeout, "request-timeout", defaultRequestTimeout, "timeout per repository resource")
	flags.BoolVar(&options.projectRepositories, "allow-project-repositories", false, "also use repository URLs declared in project POMs")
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

// options assembles remote-only resolution. It never reads Maven settings,
// local artifact repositories or host build environment variables.
func (flags *remoteFlags) options() (maven.ResolveOptions, func(), error) {
	options := maven.ResolveOptions{AllowProjectRepositories: flags.projectRepositories, MaxModels: flags.maxModels, MaxModelDepth: flags.maxModelDepth, MaxGraphDepth: flags.maxGraphDepth, Limits: flags.limits}
	options.Exploration = flags.exploration
	options.MetadataLimits = flags.metadataLimits
	if flags.timeout <= 0 || flags.requestTimeout <= 0 {
		return options, nil, fmt.Errorf("timeouts must be positive")
	}
	urls := flags.repositories
	if len(urls) == 0 {
		urls = repositories{centralURL}
	}
	settings := mavenrepo.Settings{}
	for i, address := range urls {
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
	transport := http.DefaultTransport.(*http.Transport).Clone()
	client := &http.Client{Transport: transport, Timeout: flags.requestTimeout}
	fetch := mavenrepo.HTTPFetcher(client)
	options.Repository = maven.Repository{Settings: settings, Fetch: fetch, AttemptTimeout: flags.requestTimeout}
	return options, transport.CloseIdleConnections, nil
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
