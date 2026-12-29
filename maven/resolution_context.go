package maven

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"

	"github.com/winezer0/scago/inventory"
)

const resolutionPolicy = "scago-maven/v11"

// prepareContext freezes caller collections before any discovery or branching.
// Runtime callbacks have no portable identity; their presence is recorded. Hosts
// can bind a stronger execution identity through Origin.ConfigFingerprint.
func prepareContext(options ResolveOptions) (ResolveOptions, error) {
	settings := &options.Repository.Settings
	settings.Repositories = slices.Clone(settings.Repositories)
	settings.Mirrors = slices.Clone(settings.Mirrors)
	settings.Servers = slices.Clone(settings.Servers)
	for i := range settings.Repositories {
		repository := &settings.Repositories[i]
		if repository.Releases != nil {
			value := *repository.Releases
			repository.Releases = &value
		}
		if repository.Snapshots != nil {
			value := *repository.Snapshots
			repository.Snapshots = &value
		}
	}
	if options.MaxBytes == 0 {
		options.MaxBytes = DefaultMaxBytes
	}
	if options.MaxDepth == 0 {
		options.MaxDepth = DefaultMaxDepth
	}
	if options.Repository.MaxBytes == 0 {
		options.Repository.MaxBytes = DefaultMaxBytes
	}
	if options.Repository.MaxDepth == 0 {
		options.Repository.MaxDepth = DefaultMaxDepth
	}
	if options.Repository.AttemptTimeout == 0 {
		options.Repository.AttemptTimeout = defaultAttemptTimeout
	}
	if options.Environment.JDK == "" && options.Environment.JDKPolicy == "" {
		options.Environment.JDKPolicy = inventory.MavenJDKFallback
	}
	path := options.Path
	if path == "" {
		path = DefaultPath
	}
	if options.Workspace {
		path = workspaceRoot
	}
	context := &inventory.ResolutionContext{Policy: resolutionPolicy, SourcePath: path, Limits: options.Limits,
		Maven: &inventory.MavenResolutionContext{Environment: options.Environment.Clone(), Exploration: options.Exploration, MetadataLimits: options.MetadataLimits,
			Workspace: options.Workspace, AllowProjectRepositories: options.AllowProjectRepositories, Offline: options.Repository.Offline,
			HasLocalSource: options.Repository.Local != nil, HasRemoteSource: options.Repository.Fetch != nil, HasVersionCatalog: options.Versions != nil,
			MaxModels: options.MaxModels, MaxModelDepth: options.MaxModelDepth, MaxGraphDepth: options.MaxGraphDepth,
			MaxSourceBytes: options.MaxBytes, MaxSourceDepth: options.MaxDepth, MaxMetadataBytes: options.Repository.MaxBytes,
			MaxMetadataDepth: options.Repository.MaxDepth, AttemptTimeoutNanos: int64(options.Repository.AttemptTimeout)}}
	context.Maven.Environment.Properties = nil
	for key := range options.Environment.Properties {
		context.Maven.PropertyNames = append(context.Maven.PropertyNames, key)
	}
	sort.Strings(context.Maven.PropertyNames)
	for _, repository := range settings.Repositories {
		context.Maven.Repositories = append(context.Maven.Repositories, inventory.ResolutionRepository{ID: repository.ID, URL: repository.URL, Releases: repository.Releases, Snapshots: repository.Snapshots})
	}
	for _, mirror := range settings.Mirrors {
		context.Maven.Repositories = append(context.Maven.Repositories, inventory.ResolutionRepository{ID: mirror.ID, URL: mirror.URL, MirrorOf: mirror.MirrorOf, Blocked: mirror.Blocked})
	}
	// All members are JSON-safe concrete DTOs; credentials are hashed, never
	// attached to the published context or included in error messages.
	data, err := json.Marshal(struct {
		Context     *inventory.ResolutionContext
		Environment inventory.MavenEnvironment
		Credentials any
	}{context, options.Environment, settings.Servers})
	if err != nil {
		return options, fmt.Errorf("%s: %w", invalidRepositoryOptions, err)
	}
	digest := sha256.Sum256(data)
	context.Fingerprint = hex.EncodeToString(digest[:])
	if options.Origin.ConfigFingerprint == "" {
		options.Origin.ConfigFingerprint = context.Fingerprint
	}
	options.resolutionContext = context
	return options, nil
}
