package mavenexec

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/winezer0/scago/internal/mavenlaunch"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

const (
	privatePrefix       = "scago-maven-"
	projectDirectory    = "project"
	cacheDirectory      = "repository"
	homeDirectory       = "home"
	nativeSettingsFile  = "settings.xml"
	emptyGlobalFile     = "global-settings.xml"
	nativeSettingsEmpty = "<settings/>"
	treeFileSuffix      = ".scago-tree-"
	effectiveFileSuffix = ".effective.xml"
	pathsFileSuffix     = ".paths.json"
	nativeCacheCode     = "mvn_command_cache_input_omitted"
	nativeCacheText     = "A local cache path was unavailable; native repository resolution determines whether metadata coverage is affected."
	nativeSettingsCode  = "mvn_command_settings_unsupported"
	nativeSettingsText  = "Some supplied settings sections are not represented by native execution settings; their effects remain unknown."
)

type commandWorkspace struct {
	root, project, repository, home, token string
	temporary                              string
	executable                             string
	sources                                map[string]string
	original                               fs.FS
	diagnostics                            []inventory.Diagnostic
	releases                               []func() error
	metrics                                ResourceObservation
	started                                time.Time
	outputSuffixes                         []string
	credentialNamespace                    string
	homeSources                            map[string]string
}

func newCommandWorkspace(ctx context.Context, source fs.FS, options Options) (*commandWorkspace, error) {
	executable, err := mavenlaunch.FindMaven(options.MavenHome, options.Environment)
	if err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp("", privatePrefix)
	if err != nil {
		return nil, fmt.Errorf(nativePreparationFailed)
	}
	workspace := &commandWorkspace{root: root, project: filepath.Join(root, projectDirectory), repository: filepath.Join(root, cacheDirectory), home: filepath.Join(root, homeDirectory), sources: map[string]string{}, token: rand.Text(), original: source, executable: executable}
	workspace.temporary = filepath.Join(root, "tmp")
	if err = workspace.borrow(ctx, options); err == nil {
		err = workspace.prepare(ctx, source, options)
	}
	if err != nil {
		if cleanupErr := workspace.close(); cleanupErr != nil {
			return nil, fmt.Errorf(nativePreparationFailed)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf(nativePreparationFailed)
	}
	return workspace, nil
}

func (workspace *commandWorkspace) prepare(ctx context.Context, source fs.FS, options Options) error {
	for _, directory := range []string{workspace.project, workspace.repository, workspace.home, workspace.temporary} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			return err
		}
	}
	if options.WorkDirectory == "" {
		if err := workspace.copy(ctx, source, workspace.project); err != nil {
			return err
		}
	} else {
		var err error
		workspace.sources, err = sourceSnapshot(ctx, source)
		if err != nil {
			return err
		}
	}
	if options.HomeFiles != nil {
		workspace.homeSources = map[string]string{}
		if err := workspace.copy(ctx, options.HomeFiles, workspace.home); err != nil {
			return err
		}
	}
	if local := options.Resolve.Repository.LocalRepository; local != nil {
		if err := local.Validate(); err != nil {
			return err
		}
		if err := workspace.copy(ctx, local.FS, workspace.repository); err != nil {
			return err
		}
	}
	if err := workspace.prepareCache(ctx, options); err != nil {
		return err
	}
	document := mavenrepo.SettingsDocument{}
	if options.Resolve.Settings != nil {
		document = options.Resolve.Settings.Clone()
	}
	if len(document.Unsupported) > 0 {
		workspace.diagnostics = append(workspace.diagnostics, treeDiagnostic(nativeSettingsCode, nativeSettingsText, ""))
	}
	if options.Resolve.Repository.Offline {
		offline := true
		document.Offline = &offline
	}
	namespace := workspace.token
	if workspace.credentialNamespace != "" {
		namespace = workspace.credentialNamespace
	}
	data, err := document.NativeXML(mavenrepo.NativeSettingsOptions{Routing: options.Resolve.Repository.Settings, LocalRepository: workspace.repository, CredentialNamespace: namespace})
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(workspace.root, nativeSettingsFile), data, 0600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workspace.root, emptyGlobalFile), []byte(nativeSettingsEmpty), 0600)
}

func (workspace *commandWorkspace) copy(ctx context.Context, source fs.FS, destination string) error {
	return fs.WalkDir(source, ".", func(name string, item fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			workspace.omittedInput(name, destination)
			return nil
		}
		if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
			return fmt.Errorf(nativePreparationFailed)
		}
		if item.IsDir() {
			return os.MkdirAll(filepath.Join(destination, filepath.FromSlash(name)), 0700)
		}
		if destination == workspace.project && name == ".scago-workspace.lock" {
			return nil
		}
		if !item.Type().IsRegular() {
			workspace.omittedInput(name, destination)
			return nil
		}
		digest, err := copyCommandFile(ctx, source, name, filepath.Join(destination, filepath.FromSlash(name)))
		if err != nil {
			workspace.omittedInput(name, destination)
			return nil
		}
		if destination == workspace.project {
			workspace.sources[name] = digest
		}
		if destination == workspace.home {
			workspace.homeSources[name] = digest
		}
		workspace.metrics.CopiedFiles++
		if info, err := item.Info(); err == nil {
			workspace.metrics.CopiedBytes += info.Size()
		}
		return nil
	})
}

func (workspace *commandWorkspace) omittedInput(name, destination string) {
	if destination == workspace.home {
		workspace.diagnostics = append(workspace.diagnostics, treeDiagnostic("mvn_command_home_input_omitted", "An explicitly supplied private HOME input could not be copied; its effects remain unknown.", name))
		return
	}
	workspace.omitted(name, destination == workspace.repository)
}

func copyCommandFile(ctx context.Context, source fs.FS, name, destination string) (string, error) {
	input, err := source.Open(name)
	if err != nil {
		return "", err
	}
	info, err := input.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.Join(fmt.Errorf(nativePreparationFailed), input.Close())
	}
	mode := fs.FileMode(0600)
	if info.Mode().Perm()&0111 != 0 {
		mode = 0700
	}
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return "", errors.Join(err, input.Close())
	}
	digest := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(output, digest), treeContextReader{ctx: ctx, input: input})
	err = errors.Join(copyErr, output.Close(), input.Close())
	if err != nil {
		return "", errors.Join(err, os.Remove(destination))
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func (workspace *commandWorkspace) omitted(name string, cache bool) {
	diagnostic := treeDiagnostic(nativeInputCode, nativeInputText, name)
	if cache {
		diagnostic.Code, diagnostic.Message, diagnostic.Category, diagnostic.CoverageImpact = nativeCacheCode, nativeCacheText, inventory.DiagnosticPolicy, inventory.CoverageNone
	}
	workspace.diagnostics = append(workspace.diagnostics, diagnostic)
}

func (workspace *commandWorkspace) close() error {
	var cleanup error
	if workspace.metrics.SourceMode == "borrowed" {
		root, err := os.OpenRoot(workspace.project)
		if err == nil {
			err = fs.WalkDir(root.FS(), ".", func(name string, item fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if item.IsDir() {
					return nil
				}
				for _, suffix := range workspace.outputSuffixes {
					if strings.HasSuffix(name, suffix) || strings.HasSuffix(name, suffix+pathsFileSuffix) {
						return root.Remove(filepath.FromSlash(name))
					}
				}
				return nil
			})
			err = errors.Join(err, root.Close())
		}
		cleanup = errors.Join(cleanup, err)
	}
	cleanup = errors.Join(cleanup, os.RemoveAll(workspace.root))
	for i := len(workspace.releases) - 1; i >= 0; i-- {
		cleanup = errors.Join(cleanup, workspace.releases[i]())
	}
	workspace.releases = nil
	workspace.metrics.DurationNanos = int64(time.Since(workspace.started))
	return cleanup
}
