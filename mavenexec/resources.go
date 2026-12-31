package mavenexec

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/winezer0/scago/mavenrepo"
)

// RepositoryCache is a caller-owned cache root. Namespace must identify the
// tenant, authorization domain and policy revision; scago cannot infer them.
// Effective routing/settings also partition the namespace. Only one scago
// execution leases a partition at a time. Do not point other Maven processes at
// its repository: they do not participate in this lease protocol.
type RepositoryCache struct{ Directory, Namespace string }

// ResourceObservation contains operational metrics, not dependency facts.
// SourceVerified means the borrowed source could be compared after execution.
type ResourceObservation struct {
	SourceMode          string `json:"source_mode"`
	RepositoryMode      string `json:"repository_mode"`
	RepositoryNamespace string `json:"repository_namespace,omitempty"`
	InputSnapshot       string `json:"input_snapshot,omitempty"`
	SourceVerified      bool   `json:"source_verified"`
	SourceChanged       bool   `json:"source_changed"`
	CopiedFiles         int64  `json:"copied_files"`
	CopiedBytes         int64  `json:"copied_bytes"`
	DurationNanos       int64  `json:"duration_nanos"`
	// ConfigurationDigests lists accepted project launcher configuration bytes;
	// it does not assert that every file affected each selected reactor entry.
	ConfigurationDigests map[string]string `json:"configuration_digests,omitempty"`
}

type directorySource struct{ *os.Root }

func (source *directorySource) Open(name string) (fs.File, error) { return source.Root.FS().Open(name) }

func directorySources(sources fs.FS, directory string) (fs.FS, error) {
	if directory == "" {
		return sources, nil
	}
	if sources != nil || !filepath.IsAbs(directory) {
		return nil, fmt.Errorf(nativeInvalidOptions)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, fmt.Errorf(nativePreparationFailed)
	}
	return &directorySource{root}, nil
}

func validateResources(options Options) error {
	if options.WorkDirectory != "" && !filepath.IsAbs(options.WorkDirectory) {
		return fmt.Errorf(nativeInvalidOptions)
	}
	if cache := options.Cache; cache != nil {
		if !filepath.IsAbs(cache.Directory) || strings.TrimSpace(cache.Namespace) == "" || options.Resolve.Repository.LocalRepository != nil {
			return fmt.Errorf(nativeInvalidOptions)
		}
		if options.WorkDirectory != "" && (pathContains(cache.Directory, options.WorkDirectory) || pathContains(options.WorkDirectory, cache.Directory)) {
			return fmt.Errorf(nativeInvalidOptions)
		}
	}
	return nil
}

func pathContains(parent, child string) bool {
	relative, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(child))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func (workspace *commandWorkspace) borrow(ctx context.Context, options Options) error {
	workspace.started = time.Now()
	workspace.metrics.SourceMode, workspace.metrics.RepositoryMode = "private_copy", "temporary"
	if options.WorkDirectory != "" {
		resolved, err := filepath.EvalSymlinks(options.WorkDirectory)
		if err != nil {
			return err
		}
		// Resolve roots before checking aliases, not just their lexical spellings.
		if options.Cache != nil {
			if err := os.MkdirAll(options.Cache.Directory, 0700); err != nil {
				return err
			}
			cache, err := filepath.EvalSymlinks(options.Cache.Directory)
			if err != nil || pathContains(cache, resolved) || pathContains(resolved, cache) {
				return fmt.Errorf(nativeInvalidOptions)
			}
		}
		release, err := acquireLease(ctx, filepath.Join(resolved, ".scago-workspace.lock"))
		if err != nil {
			return err
		}
		workspace.releases = append(workspace.releases, release)
		workspace.project, workspace.metrics.SourceMode = resolved, "borrowed"
	}
	return nil
}

func (workspace *commandWorkspace) prepareCache(ctx context.Context, options Options) error {
	cache := options.Cache
	if cache == nil {
		return nil
	}
	document := mavenrepo.SettingsDocument{}
	if options.Resolve.Settings != nil {
		document = options.Resolve.Settings.Clone()
	}
	// Without a managed catch-all mirror, project repository IDs can conceal
	// different URLs. Conservatively partition by source as well. A managed mirror
	// enables cross-project reuse inside the same authorized routing domain.
	snapshot := workspace.sources
	for _, mirror := range document.BindRouting(options.Resolve.Repository.Settings, nil).Mirrors {
		if mirror.MirrorOf == "*" {
			snapshot = nil
			break
		}
	}
	key, err := json.Marshal(struct {
		Namespace                                              string
		Routing, Settings, Properties, Environment, JVMOptions any
		Source, Home                                           map[string]string
	}{cache.Namespace, options.Resolve.Repository.Settings, options.Resolve.Settings, options.Resolve.Environment.Properties, options.Environment, options.JVMOptions, snapshot, workspace.homeSources})
	if err != nil {
		return fmt.Errorf(nativeInvalidOptions)
	}
	namespace := nativeDigest(key)
	partition := filepath.Join(cache.Directory, namespace)
	if err := os.MkdirAll(partition, 0700); err != nil {
		return err
	}
	release, err := acquireLease(ctx, filepath.Join(partition, ".lease"))
	if err != nil {
		return err
	}
	workspace.releases = append(workspace.releases, release)
	workspace.repository = filepath.Join(partition, cacheDirectory)
	workspace.metrics.RepositoryMode, workspace.metrics.RepositoryNamespace = "persistent", namespace
	if err := os.MkdirAll(workspace.repository, 0700); err != nil {
		return err
	}
	// Keep credential aliases stable within this partition without deriving the
	// private alias salt from a publicly reportable cache fingerprint.
	workspace.credentialNamespace, err = cacheCredentialNamespace(partition)
	return err
}

func cacheCredentialNamespace(partition string) (string, error) {
	name := filepath.Join(partition, ".credential-namespace")
	if file, err := os.Open(name); err == nil {
		data, readErr := io.ReadAll(io.LimitReader(file, 129))
		err = errors.Join(readErr, file.Close())
		value := string(data)
		if err != nil || len(value) < 26 || len(value) > 128 || strings.IndexFunc(value, func(r rune) bool { return !(r >= 'A' && r <= 'Z' || r >= '2' && r <= '7') }) >= 0 {
			return "", fmt.Errorf(nativePreparationFailed)
		}
		return value, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	value := rand.Text()
	file, err := os.CreateTemp(partition, ".credential-pending-")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, writeErr := io.WriteString(file, value)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return "", err
	}
	if err := os.Rename(file.Name(), name); err != nil {
		return "", err
	}
	return value, nil
}

func sourceSnapshot(ctx context.Context, source fs.FS, generated ...string) (map[string]string, error) {
	files := map[string]string{}
	err := fs.WalkDir(source, ".", func(name string, item fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		if item.IsDir() || name == ".scago-workspace.lock" {
			return nil
		}
		for _, suffix := range generated {
			if strings.HasSuffix(name, suffix) || strings.HasSuffix(name, suffix+pathsFileSuffix) {
				return nil
			}
		}
		if !item.Type().IsRegular() {
			return fmt.Errorf(nativePreparationFailed)
		}
		input, err := source.Open(name)
		if err != nil {
			return err
		}
		digest := sha256.New()
		_, readErr := io.Copy(digest, treeContextReader{ctx: ctx, input: input})
		if err = errors.Join(readErr, input.Close()); err != nil {
			return err
		}
		files[name] = hex.EncodeToString(digest.Sum(nil))
		return nil
	})
	return files, err
}
