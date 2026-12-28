package localpackage

import (
	"context"
	"fmt"
	"strings"
)

// Identity keeps the effective package version separate from the file declaration.
type Identity struct{ Name, Version, VersionSource string }
type archiveResult struct {
	metadata Metadata
	err      error
}

// Resolver caches archive reads for one lockfile. It must not be shared concurrently
// or reused across scans, since local files can change between scans.
type Resolver struct {
	root, base string
	archives   map[string]archiveResult
}

// NewResolver scopes local metadata reads to a project and lockfile directory.
func NewResolver(projectRoot, base string) *Resolver {
	return &Resolver{root: projectRoot, base: base, archives: map[string]archiveResult{}}
}

// Resolve prefers a concrete lockfile identity, otherwise reads archive metadata.
// A mismatching name returns ErrIdentityConflict; an unresolved source never becomes
// a package version. The caller retains declarations and attaches diagnostic evidence.
func (r *Resolver) Resolve(ctx context.Context, name, source string, locked Metadata) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, err
	}
	if !strings.HasPrefix(source, FilePrefix) {
		return Identity{}, ErrPath
	}
	if locked.Name == "" {
		locked.Name = name
	}
	if ValidIdentity(locked.Name, locked.Version) {
		return checkedIdentity(name, locked, VersionSourceLockfile)
	}
	result, ok := r.archives[source]
	if !ok {
		if len(r.archives) >= MaxArchives {
			return Identity{}, ErrLimit
		}
		result.metadata, result.err = Read(ctx, r.root, r.base, source)
		// Identity caching does not retain potentially large dependency maps.
		result.metadata.Dependencies, result.metadata.OptionalDependencies = nil, nil
		r.archives[source] = result
	}
	if result.err != nil {
		return Identity{}, result.err
	}
	return checkedIdentity(name, result.metadata, VersionSourceArchive)
}

func checkedIdentity(name string, metadata Metadata, origin string) (Identity, error) {
	if name != "" && name != metadata.Name {
		return Identity{}, fmt.Errorf("%w: declared %q, metadata %q", ErrIdentityConflict, name, metadata.Name)
	}
	return Identity{Name: metadata.Name, Version: metadata.Version, VersionSource: origin}, nil
}
