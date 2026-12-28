// Package npmsource resolves npm source identities using lock metadata and bounded local archives.
// It never extracts files, executes code or resolves dependencies over a network.
package npmsource

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"deps.dev/util/semver"
)

// Source declarations, version provenance and diagnostic codes are shared by SDKs.
const (
	VersionSourceRemoteLockfile = "remote_lockfile"
	FilePrefix                  = "file:"
	VersionSourceArchive        = "local_archive"
	VersionSourceLocalLockfile  = "local_lockfile"
	DiagnosticUnresolved        = "package_source_unresolved"
	DiagnosticConflict          = "package_source_identity_conflict"
	ContextSource               = "npm_package_source"
)

// Default budgets bound each archive and the number of archive attempts per lockfile.
// MaxArchiveBytes applies independently to compressed input and expanded tar data.
const (
	MaxArchiveBytes  int64 = 32 << 20
	MaxMetadataBytes int64 = 1 << 20
	MaxEntries             = 4096
	MaxArchives            = 128
	ReadTimeout            = 2 * time.Second
	metadataPath           = "package/package.json"
)

var (
	ErrLimit            = errors.New("local package archive resource limit exceeded")
	ErrMetadata         = errors.New("local package metadata is missing, invalid or ambiguous")
	ErrPath             = errors.New("local package source is outside the project or unsupported")
	ErrIdentityConflict = errors.New("local package identity conflicts with locked declaration")
)

// Metadata is package-authored identity, not a guarantee of registry equivalence.
// Dependencies are declarations only; callers must not invent resolved graph edges.
type Metadata struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Dependencies         map[string]string `json:"dependencies,omitempty"`
	OptionalDependencies map[string]string `json:"optionalDependencies,omitempty"`
}

// ValidIdentity requires an npm package name and a concrete semantic version.
func ValidIdentity(name, version string) bool {
	if len(name) > 214 || len(version) > 256 {
		return false
	}
	parts := strings.Split(name, "/")
	if len(parts) == 2 && strings.HasPrefix(parts[0], "@") {
		parts[0] = strings.TrimPrefix(parts[0], "@")
	} else if len(parts) != 1 {
		return false
	}
	for _, part := range parts {
		if part == "" || part[0] == '.' || part[0] == '_' {
			return false
		}
		for _, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~", c)) {
				return false
			}
		}
	}
	if strings.ContainsAny(version, " \t\r\n/:") {
		return false
	}
	v, err := semver.NPM.Parse(version)
	return err == nil && !v.IsWildcard() && strings.Count(strings.SplitN(strings.SplitN(strings.TrimPrefix(version, "v"), "+", 2)[0], "-", 2)[0], ".") == 2
}

// ReadLocalArchive opens source relative to base (a project-relative lockfile directory).
// os.Root confines path and symlink resolution to projectRoot. Only regular
// .tgz/.tar.gz/.tar files are read. Callers may cache the result within one scan.
func ReadLocalArchive(ctx context.Context, projectRoot, base, source string) (Metadata, error) {
	ctx, cancel := context.WithTimeout(ctx, ReadTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return Metadata{}, err
	}
	if !strings.HasPrefix(source, FilePrefix) {
		return Metadata{}, ErrPath
	}
	rel := strings.ReplaceAll(strings.TrimPrefix(source, FilePrefix), "\\", "/")
	if rel == "" || strings.ContainsAny(rel, ":\x00") || path.IsAbs(rel) {
		return Metadata{}, ErrPath
	}
	rel = path.Clean(path.Join(strings.ReplaceAll(base, "\\", "/"), rel))
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		return Metadata{}, ErrPath
	}
	root, err := os.OpenRoot(projectRoot)
	if err != nil {
		return Metadata{}, fmt.Errorf("open project root: %w", err)
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return Metadata{}, fmt.Errorf("open local archive: %w", err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Metadata{}, err
	}
	if !st.Mode().IsRegular() {
		return Metadata{}, ErrPath
	}
	if st.Size() > MaxArchiveBytes {
		return Metadata{}, ErrLimit
	}
	var reader io.Reader = &contextReader{ctx: ctx, reader: f}
	switch {
	case strings.HasSuffix(rel, ".tgz"), strings.HasSuffix(rel, ".tar.gz"):
		gz, e := gzip.NewReader(reader)
		if e != nil {
			return Metadata{}, e
		}
		defer gz.Close()
		reader = gz
	case strings.HasSuffix(rel, ".tar"):
	default:
		return Metadata{}, ErrPath
	}
	return readTar(ctx, reader)
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func readTar(ctx context.Context, reader io.Reader) (Metadata, error) {
	budget := &io.LimitedReader{R: &contextReader{ctx: ctx, reader: reader}, N: MaxArchiveBytes + 1}
	tr := tar.NewReader(budget)
	var result Metadata
	found := false
	for count := 0; ; count++ {
		h, err := tr.Next()
		if budget.N <= 0 {
			return Metadata{}, ErrLimit
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return Metadata{}, err
		}
		if count >= MaxEntries || h.Size > MaxArchiveBytes {
			return Metadata{}, ErrLimit
		}
		// Match only the canonical regular metadata entry, never a link target.
		if strings.TrimPrefix(h.Name, "./") != metadataPath {
			continue
		}
		if found || h.Typeflag != tar.TypeReg || h.Size > MaxMetadataBytes {
			return Metadata{}, ErrMetadata
		}
		data, err := io.ReadAll(io.LimitReader(tr, MaxMetadataBytes+1))
		if err != nil {
			return Metadata{}, err
		}
		if int64(len(data)) > MaxMetadataBytes {
			return Metadata{}, ErrLimit
		}
		if err = decodeMetadata(data, &result); err != nil {
			return Metadata{}, ErrMetadata
		}
		found = true
	}
	if !found || !ValidIdentity(result.Name, result.Version) {
		return Metadata{}, ErrMetadata
	}
	return result, ctx.Err()
}

// decodeMetadata rejects duplicate top-level keys rather than choosing one identity.
func decodeMetadata(data []byte, result *Metadata) error {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return ErrMetadata
	}
	seen := map[string]bool{}
	for decoder.More() {
		token, err = decoder.Token()
		if err != nil {
			return ErrMetadata
		}
		key, ok := token.(string)
		if !ok || seen[key] {
			return ErrMetadata
		}
		seen[key] = true
		var value json.RawMessage
		if err = decoder.Decode(&value); err != nil {
			return ErrMetadata
		}
	}
	if _, err = decoder.Token(); err != nil {
		return ErrMetadata
	}
	if _, err = decoder.Token(); err != io.EOF {
		return ErrMetadata
	}
	return json.Unmarshal(data, result)
}
