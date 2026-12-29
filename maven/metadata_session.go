package maven

import (
	"context"
	"slices"

	"github.com/winezer0/scago/mavenrepo"
)

const (
	callerCatalogPrefix   = "caller:"
	nativeCatalogPrefix   = "native:"
	localDescriptorPrefix = "local:"
)

// catalog freezes only successful published catalogs (including valid empty
// catalogs). Reactor facts remain hypothesis-local and are combined afterwards.
func (sources *projectSources) catalog(ctx context.Context, key string, fetch func(context.Context) ([]string, error)) ([]string, bool) {
	if ctx.Err() != nil {
		return nil, false
	}
	if versions, exists := sources.published[key]; exists {
		return slices.Clone(versions), true
	}
	versions, err := fetch(ctx)
	if err != nil || ctx.Err() != nil {
		return nil, false
	}
	// This cache is an optimization; reaching its entry bound does not turn a
	// successful catalog read into missing dependency evidence.
	if len(sources.published) < sources.options.MaxModels {
		sources.published[key] = slices.Clone(versions)
	}
	return versions, true
}

// descriptor revalidates the immutable raw model in the current hypothesis.
// Only accepted reads enter the task-local store; failures and cancellation do
// not. Effective models, coverage diagnostics and profile choices stay separate.
func (sources *projectSources) descriptor(ctx context.Context, repository Repository, requested Artifact, validate descriptorValidator) (ModelResult, error) {
	repository.session = sources
	return repository.resolvePOM(ctx, requested, validate)
}

func (repository Repository) accepted(ctx context.Context, key string, artifact Artifact, validate descriptorValidator) (ModelResult, bool, error) {
	if err := ctx.Err(); err != nil {
		return ModelResult{}, true, err
	}
	if repository.session == nil {
		return ModelResult{}, false, nil
	}
	cached, exists := repository.session.descriptors[key]
	if !exists {
		return ModelResult{}, false, nil
	}
	// A cached source rejected by this hypothesis stays frozen. Let the normal
	// route/SNAPSHOT fallback continue, without fetching different bytes from it.
	if err := validate(*cached.POM, artifact, cached.SHA256); err != nil {
		return ModelResult{}, true, err
	}
	cached.Diagnostics = slices.Clone(cached.Diagnostics)
	return cached, true, ctx.Err()
}

func (repository Repository) remember(ctx context.Context, key string, result ModelResult) {
	if repository.session == nil || ctx.Err() != nil || result.POM == nil {
		return
	}
	if _, exists := repository.session.descriptors[key]; !exists {
		repository.session.descriptors[key] = result
	}
}

func (repository Repository) localModel(ctx context.Context, artifact Artifact, validate descriptorValidator) (ModelResult, error) {
	key := localDescriptorPrefix + descriptorKey(artifact, repository)
	if cached, exists, err := repository.accepted(ctx, key, artifact, validate); exists {
		return cached, err
	}
	data, err := repository.Local(ctx, artifact)
	if err != nil {
		return ModelResult{}, err
	}
	result, err := repository.accept(ctx, data, artifact, validate)
	if err == nil {
		repository.remember(ctx, key, result)
	}
	return result, err
}

func descriptorSourceKey(route mavenrepo.Route, resource string) string {
	settings := mavenrepo.Settings{Repositories: []mavenrepo.Repository{route.Repository}, Servers: []mavenrepo.Server{{ID: route.Repository.ID, Username: route.Username, Password: route.Password}}}
	return repositoryKey(settings) + ":" + resource
}

func descriptorKey(artifact Artifact, repository Repository) string {
	return remoteModelPrefix + artifact.gav() + ":" + repositoryKey(repository.Settings)
}

type snapshotSelection struct {
	version       string
	cleanupFailed bool
}

func (repository Repository) snapshotSelection(ctx context.Context, route mavenrepo.Route, artifact Artifact) (snapshotSelection, error) {
	if err := ctx.Err(); err != nil {
		return snapshotSelection{}, err
	}
	resource := artifact.directory() + "/" + metadataFilename
	if repository.session != nil {
		if accepted, exists := repository.session.snapshots[descriptorSourceKey(route, resource)]; exists {
			return accepted, nil
		}
	}
	metadata, cleanupFailed, err := repository.read(ctx, route, resource)
	if err != nil {
		return snapshotSelection{}, err
	}
	version, err := snapshotPOMVersion(ctx, metadata, artifact, repository.MaxDepth)
	return snapshotSelection{version: version, cleanupFailed: cleanupFailed}, err
}

// A metadata selection is frozen only after its selected POM was accepted;
// missing/invalid selected resources can therefore recover on a later attempt.
func (repository Repository) rememberSnapshot(ctx context.Context, route mavenrepo.Route, artifact Artifact, selected snapshotSelection) {
	if repository.session == nil || ctx.Err() != nil {
		return
	}
	key := descriptorSourceKey(route, artifact.directory()+"/"+metadataFilename)
	if _, exists := repository.session.snapshots[key]; !exists {
		repository.session.snapshots[key] = selected
	}
}
