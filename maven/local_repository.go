package maven

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strings"
)

const (
	localCallbackPrefix   = "callback:"
	localFilesystemPrefix = "filesystem:"
	localMetadataPrefix   = "maven-metadata-"
	localMetadataID       = "local"
)

type localDescriptorSource struct {
	key, resource string
	read          func(context.Context) ([]byte, error)
}

func (repository Repository) localModel(ctx context.Context, artifact Artifact, validate descriptorValidator) (ModelResult, error) {
	var failure error
	if repository.Local != nil {
		input := localDescriptorSource{key: localCallbackPrefix, resource: artifact.gav(), read: func(ctx context.Context) ([]byte, error) { return repository.Local(ctx, artifact) }}
		result, err := repository.acceptLocal(ctx, artifact, validate, input)
		if err == nil {
			return result, nil
		}
		failure = err
	}
	if repository.LocalRepository == nil || ctx.Err() != nil {
		return ModelResult{}, errors.Join(failure, ctx.Err())
	}
	input := localDescriptorSource{key: localFilesystemPrefix, resource: artifact.pomPath(artifact.Version), read: func(ctx context.Context) ([]byte, error) {
		return repository.localResource(ctx, artifact.pomPath(artifact.Version))
	}}
	result, err := repository.acceptLocal(ctx, artifact, validate, input)
	if err == nil {
		return result, nil
	}
	failure = errors.Join(failure, err)
	if !mutableSnapshot(artifact.Version) || ctx.Err() != nil {
		return ModelResult{}, errors.Join(failure, ctx.Err())
	}
	result, err = repository.localSnapshot(ctx, artifact, validate)
	if err == nil {
		return result, nil
	}
	return ModelResult{}, errors.Join(failure, err)
}

func (repository Repository) acceptLocal(ctx context.Context, artifact Artifact, validate descriptorValidator, input localDescriptorSource) (ModelResult, error) {
	key := localDescriptorPrefix + input.key + input.resource + ":" + descriptorKey(artifact, repository)
	if cached, exists, err := repository.accepted(ctx, key, artifact, validate); exists {
		return cached, err
	}
	if err := repository.localReadAllowed(artifact.gav()); err != nil {
		return ModelResult{}, err
	}
	data, err := input.read(ctx)
	if input.key == localCallbackPrefix {
		err = errors.Join(err, repository.meterLocal(artifact.gav(), len(data)))
	}
	if err != nil {
		return ModelResult{}, err
	}
	result, err := repository.accept(ctx, data, artifact, validate)
	if err != nil {
		return ModelResult{}, err
	}
	result.Resource = input.resource
	if input.key == localFilesystemPrefix {
		result.RepositoryID = localMetadataID
	}
	if err = repository.remember(ctx, key, result); err != nil {
		return ModelResult{}, err
	}
	return result, nil
}

func (repository Repository) localResource(ctx context.Context, resource string) ([]byte, error) {
	if err := repository.localReadAllowed(resource); err != nil {
		return nil, err
	}
	if repository.session == nil {
		return repository.LocalRepository.Read(ctx, resource)
	}
	limit := repository.LocalRepository.MaxBytes
	if limit == 0 {
		limit = repository.MaxBytes
	}
	return readSnapshot(ctx, repository.LocalRepository.FS, resource, limit, repository.session.budget.metadata)
}

func (repository Repository) meterLocal(resource string, size int) error {
	if repository.session == nil {
		return nil
	}
	return repository.session.budget.metadata.consume(resource, int64(size))
}

func (repository Repository) localReadAllowed(resource string) error {
	if repository.session == nil || !repository.session.budget.metadata.readBlocked {
		return nil
	}
	budget := repository.session.budget.metadata
	return budget.failure(diagnosticMetadataReadLimit, resource, budget.read, budget.limits.MaxReadBytes)
}

func (repository Repository) localSnapshot(ctx context.Context, artifact Artifact, validate descriptorValidator) (ModelResult, error) {
	entries, err := fs.ReadDir(repository.LocalRepository.FS, artifact.directory())
	if err != nil {
		return ModelResult{}, err
	}
	if len(entries) > defaultModelLimit {
		return ModelResult{}, ErrLimit
	}
	var failure error
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), localMetadataPrefix) || !strings.HasSuffix(entry.Name(), ".xml") {
			continue
		}
		result, err := repository.localSnapshotMetadata(ctx, artifact, validate, path.Join(artifact.directory(), entry.Name()))
		if err == nil {
			return result, nil
		}
		failure = errors.Join(failure, err)
	}
	if failure == nil {
		failure = fs.ErrNotExist
	}
	return ModelResult{}, failure
}

func (repository Repository) localSnapshotMetadata(ctx context.Context, artifact Artifact, validate descriptorValidator, resource string) (ModelResult, error) {
	selected, err := repository.localSnapshotSelection(ctx, artifact, resource)
	if err != nil {
		return ModelResult{}, err
	}
	input := localDescriptorSource{key: localFilesystemPrefix, resource: artifact.pomPath(selected.version), read: func(ctx context.Context) ([]byte, error) {
		return repository.localResource(ctx, artifact.pomPath(selected.version))
	}}
	result, err := repository.acceptLocal(ctx, artifact, validate, input)
	if err != nil {
		return ModelResult{}, err
	}
	if repository.session != nil {
		key := localDescriptorPrefix + resource
		if err = repository.session.budget.metadata.retain(key, resource, selected.inputBytes); err != nil {
			return ModelResult{}, err
		}
		repository.session.snapshots[key] = selected
	}
	return result, nil
}

func (repository Repository) localSnapshotSelection(ctx context.Context, artifact Artifact, resource string) (snapshotSelection, error) {
	if repository.session != nil {
		if selected, exists := repository.session.snapshots[localDescriptorPrefix+resource]; exists {
			return selected, ctx.Err()
		}
	}
	data, err := repository.localResource(ctx, resource)
	if err != nil {
		return snapshotSelection{}, err
	}
	version, err := snapshotPOMVersion(ctx, data, artifact, repository.MaxDepth)
	return snapshotSelection{version: version, inputBytes: int64(len(data))}, err
}
