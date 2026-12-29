package mavenrepo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
)

const invalidLocalSource = "invalid Maven local repository resource"
const defaultLocalBytes = 4 << 20
const maxLocalVersionEntries = 10000

// LocalRepository reads an explicitly supplied, caller-owned repository snapshot.
// Use an os.Root-backed FS for native directories; this type never discovers a
// host directory. It neither writes artifacts nor executes Maven.
type LocalRepository struct {
	FS       fs.FS
	MaxBytes int
}

// Validate checks explicit source configuration without reading the filesystem.
func (repository LocalRepository) Validate() error {
	if repository.FS == nil || repository.MaxBytes < 0 {
		return fmt.Errorf(invalidLocalSource)
	}
	return nil
}

// Read reads one regular resource under FS with a bounded allocation. The caller
// owns returned bytes; cancellation and close/read failures are preserved.
func (repository LocalRepository) Read(ctx context.Context, resource string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if repository.FS == nil || !fs.ValidPath(resource) || strings.Contains(resource, "\\") || strings.Contains(resource, ":") {
		return nil, fmt.Errorf(invalidLocalSource)
	}
	limit := repository.MaxBytes
	if limit == 0 {
		limit = defaultLocalBytes
	}
	if limit < 0 {
		return nil, fmt.Errorf(invalidLocalSource)
	}
	file, err := repository.FS.Open(resource)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.Join(fs.ErrInvalid, err, file.Close())
	}
	data, readErr := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	closeErr := file.Close()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) > limit {
		return data, fmt.Errorf(invalidLocalSource)
	}
	return data, errors.Join(readErr, closeErr)
}

// Versions returns locally installed version directories containing a POM.
// Descriptor identity is subsequently validated by the normal Maven resolver;
// directory names alone never establish a selected version or dependency graph.
func (repository LocalRepository) Versions(ctx context.Context, group, artifact string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if repository.FS == nil || !validCoordinate(group) || !validCoordinate(artifact) {
		return nil, fmt.Errorf(invalidLocalSource)
	}
	for _, part := range strings.Split(group, ".") {
		if !validCoordinate(part) {
			return nil, fmt.Errorf(invalidLocalSource)
		}
	}
	base := strings.ReplaceAll(group, ".", "/") + "/" + artifact
	entries, err := fs.ReadDir(repository.FS, base)
	if err != nil {
		return nil, err
	}
	if len(entries) > maxLocalVersionEntries {
		return nil, fmt.Errorf(invalidLocalSource)
	}
	var versions []string
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() || !validCoordinate(entry.Name()) {
			continue
		}
		filename := path.Join(base, entry.Name(), artifact+"-"+entry.Name()+".pom")
		info, err := fs.Stat(repository.FS, filename)
		if err == nil && info.Mode().IsRegular() {
			versions = append(versions, entry.Name())
		}
	}
	slices.Sort(versions)
	return versions, nil
}
