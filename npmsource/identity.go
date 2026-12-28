package npmsource

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Identity keeps the effective package version separate from the file declaration.
type Identity struct{ Name, Version, VersionSource string }
type archiveResult struct {
	metadata Metadata
	err      error
}

// Resolver resolves local/HTTP(S) sources and caches local archive reads for one lockfile. It must not be shared concurrently
// or reused across scans, since local files can change between scans.
type Resolver struct {
	root, base string
	archives   map[string]archiveResult
}

// NewResolver scopes local metadata reads to a project and lockfile directory.
func NewResolver(projectRoot, base string) *Resolver {
	return &Resolver{root: projectRoot, base: base, archives: map[string]archiveResult{}}
}

// Resolve prefers a concrete lockfile identity. Only file: sources may read local
// archives; remote sources without concrete lock metadata are never downloaded.
// A mismatching name returns ErrIdentityConflict; an unresolved source never becomes
// a package version. The caller retains declarations and attaches diagnostic evidence.
func (r *Resolver) Resolve(ctx context.Context, name, source string, locked Metadata) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, err
	}
	if !IsSource(source) {
		return Identity{}, ErrPath
	}
	if locked.Name == "" {
		locked.Name = name
	}
	if ValidIdentity(locked.Name, locked.Version) {
		origin := VersionSourceLocalLockfile
		if IsRemote(source) {
			origin = VersionSourceRemoteLockfile
		}
		return checkedIdentity(name, locked, origin)
	}
	if IsRemote(source) {
		return Identity{}, ErrRemoteMetadata
	}
	result, ok := r.archives[source]
	if !ok {
		if len(r.archives) >= MaxArchives {
			return Identity{}, ErrLimit
		}
		result.metadata, result.err = ReadLocalArchive(ctx, r.root, r.base, source)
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

// ErrRemoteMetadata indicates that no concrete lock identity is available for a
// remote archive. This resolver deliberately does not download remote content.
var ErrRemoteMetadata = errors.New("remote archive has no concrete lockfile identity; remote download is disabled")

// IsRemote reports an absolute HTTP(S) package source. No network access occurs.
func IsRemote(source string) bool {
	parsed, err := url.Parse(source)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}

// IsSource distinguishes supported source declarations from registry version syntax.
func IsSource(source string) bool { return strings.HasPrefix(source, FilePrefix) || IsRemote(source) }
