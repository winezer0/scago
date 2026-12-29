package maven

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

type sourceModel struct {
	pom       POM
	filename  string
	reference inventory.Reference
}

// projectSources owns one Resolve's budget and accepted source snapshots across
// reactor rebuilds/hypotheses. Failed/canceled reads never enter its stores.
// Effective models stay hypothesis-local; profile activation cannot leak.
type projectSources struct {
	fs                 fs.FS
	options            ResolveOptions
	accepted           map[string]*sourceModel
	descriptors        map[string]ModelResult
	published          map[string][]string
	snapshots          map[string]snapshotSelection
	budget             *scanBudget
	coreExtensions     []inventory.Diagnostic
	extensionArtifacts map[string]extensionProof
}

func newProjectSources(files fs.FS, options ResolveOptions) *projectSources {
	return &projectSources{fs: files, options: options, accepted: map[string]*sourceModel{}, descriptors: map[string]ModelResult{}, published: map[string][]string{}, snapshots: map[string]snapshotSelection{}, budget: newScanBudget(options)}
}

func readSnapshot(ctx context.Context, files fs.FS, filename string, limit int, budget *metadataBudget) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !fs.ValidPath(filename) {
		return nil, fs.ErrInvalid
	}
	if limit <= 0 {
		limit = DefaultMaxBytes
	}
	file, err := files.Open(filename)
	if err != nil {
		return nil, err
	}
	info, statErr := file.Stat()
	if statErr != nil || !info.Mode().IsRegular() {
		return nil, errors.Join(fs.ErrInvalid, statErr, file.Close())
	}
	data, readErr := io.ReadAll(io.LimitReader(budget.reader(file, filename), int64(limit)+1))
	closeErr := file.Close()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, ErrLimit
	}
	return data, errors.Join(readErr, closeErr)
}

func sourceReference(filename, snapshot string, origin inventory.Origin) inventory.Reference {
	return inventory.Reference{Kind: inventory.EvidenceManifest, AnalyzerID: origin.AnalyzerID, RunID: origin.RunID,
		InputSnapshot: snapshot, Location: &inventory.Location{Path: filename, Snapshot: snapshot, LineBase: -1, ColumnBase: -1}}
}

func (sources *projectSources) read(ctx context.Context, filename string) (*sourceModel, error) {
	model, _, err := sources.readWithSnapshot(ctx, filename)
	return model, err
}

func (sources *projectSources) readWithSnapshot(ctx context.Context, filename string) (*sourceModel, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if accepted := sources.accepted[filename]; accepted != nil {
		return accepted, accepted.reference.InputSnapshot, nil
	}
	if !sources.budget.admitModel(fileModelPrefix + filename) {
		return nil, "", errResolutionBudget
	}
	data, err := readSnapshot(ctx, sources.fs, filename, sources.options.MaxBytes, sources.budget.metadata)
	if err != nil {
		return nil, "", err
	}
	digest := sha256.Sum256(data)
	snapshot := hex.EncodeToString(digest[:])
	pom, err := Parse(ctx, data, sources.options.Options)
	if err != nil {
		return nil, snapshot, err
	}
	accepted, err := sources.accept(filename, pom, data)
	return accepted, snapshot, err
}

func (sources *projectSources) accept(filename string, pom POM, data []byte) (*sourceModel, error) {
	if err := sources.budget.metadata.retain(fileModelPrefix+filename, filename, int64(len(data))); err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data)
	model := &sourceModel{pom: pom, filename: filename, reference: sourceReference(filename, hex.EncodeToString(digest[:]), sources.options.Origin)}
	sources.accepted[filename] = model
	return model, nil
}

func relativePOM(owner, relative string) (string, bool) {
	if relative == "" {
		return "", false
	}
	name := path.Clean(path.Join(path.Dir(owner), strings.ReplaceAll(relative, "\\", "/")))
	if !strings.HasSuffix(name, ".xml") {
		name = path.Join(name, DefaultPath)
	}
	return name, fs.ValidPath(name) && !strings.Contains(name, ":")
}

func (r *resolution) discoverModules(entry string) ([]*effectiveModel, error) {
	var roots []*effectiveModel
	visited, active := map[string]bool{}, map[string]bool{}
	var walk func(string, int) error
	walk = func(filename string, depth int) error {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		if active[filename] {
			r.discoveryDiagnostics = append(r.discoveryDiagnostics, diagnostic(diagnosticModelCycle, modelCycleMessage, filename))
			return nil
		}
		if visited[filename] {
			return nil
		}
		// Selection precedes parsing and graph retention. A selected missing or
		// depth-limited module must never be described as an inactive profile.
		r.selectedInputs[filename] = true
		if depth >= r.options.MaxModelDepth {
			r.discoveryDiagnostics = append(r.discoveryDiagnostics, budgetDiagnostic(filename))
			return nil
		}
		visited[filename], active[filename] = true, true
		defer delete(active, filename)
		model, err := r.fileModel(filename)
		if err != nil {
			if filename == entry {
				return err
			}
			if errors.Is(err, errResolutionBudget) {
				r.discoveryDiagnostics = append(r.discoveryDiagnostics, budgetDiagnostic(filename))
			} else {
				r.discoveryDiagnostics = append(r.discoveryDiagnostics, diagnostic(diagnosticModuleUnavailable, moduleUnavailableMessage, filename))
			}
			return nil
		}
		roots = append(roots, model)
		for _, module := range model.modules {
			name, ok := modulePath(model, module)
			if !ok {
				r.discoveryDiagnostics = append(r.discoveryDiagnostics, diagnostic(diagnosticModuleUnavailable, moduleUnavailableMessage, filename))
				continue
			}
			if err := walk(name, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	err := walk(entry, 0)
	return roots, err
}

func repositoryKey(settings mavenrepo.Settings) string {
	// JSON replaces invalid UTF-8 in strings. Encode opaque routing/credential
	// bytes losslessly first, so distinct caller credentials cannot share a key.
	encode := func(value string) string { return hex.EncodeToString([]byte(value)) }
	settings.Repositories = append([]mavenrepo.Repository(nil), settings.Repositories...)
	for i := range settings.Repositories {
		settings.Repositories[i].ID = encode(settings.Repositories[i].ID)
		settings.Repositories[i].URL = encode(settings.Repositories[i].URL)
		settings.Repositories[i].Layout = encode(settings.Repositories[i].Layout)
	}
	settings.Mirrors = append([]mavenrepo.Mirror(nil), settings.Mirrors...)
	for i := range settings.Mirrors {
		settings.Mirrors[i].ID = encode(settings.Mirrors[i].ID)
		settings.Mirrors[i].URL = encode(settings.Mirrors[i].URL)
		settings.Mirrors[i].MirrorOf = encode(settings.Mirrors[i].MirrorOf)
		settings.Mirrors[i].Layout = encode(settings.Mirrors[i].Layout)
		settings.Mirrors[i].MirrorOfLayouts = encode(settings.Mirrors[i].MirrorOfLayouts)
	}
	settings.Servers = append([]mavenrepo.Server(nil), settings.Servers...)
	for i := range settings.Servers {
		settings.Servers[i].ID = encode(settings.Servers[i].ID)
		settings.Servers[i].Username = encode(settings.Servers[i].Username)
		settings.Servers[i].Password = encode(settings.Servers[i].Password)
		settings.Servers[i].Origins = slices.Clone(settings.Servers[i].Origins)
		for j := range settings.Servers[i].Origins {
			settings.Servers[i].Origins[j] = encode(settings.Servers[i].Origins[j])
		}
	}
	data, _ := json.Marshal(settings) // Routing settings contain only JSON primitives.
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func mergeRepositories(dominant, fallback []mavenrepo.Repository) []mavenrepo.Repository {
	result := append([]mavenrepo.Repository(nil), dominant...)
	seen := map[string]bool{}
	for _, repo := range result {
		seen[repo.ID] = true
	}
	for _, repo := range fallback {
		if !seen[repo.ID] {
			result = append(result, repo)
			seen[repo.ID] = true
		}
	}
	return result
}

func (r *resolution) repository(repositories []mavenrepo.Repository) Repository {
	repository := r.options.Repository
	repository.session = r.sources
	repository.Fetch = r.sources.budget.metadata.fetch(repository.Fetch)
	if r.options.Settings != nil {
		repository.Settings = r.options.Settings.BindRouting(repository.Settings, r.externalSettings().repositories)
	}
	if r.options.AllowProjectRepositories {
		repository.Settings.Repositories = mergeRepositories(repository.Settings.Repositories, repositories)
	}
	return repository
}

// release drops task-owned metadata only after the normalized result has taken
// ownership of its evidence. Transport readers are closed at each read site.
func (sources *projectSources) release() {
	sources.accepted, sources.descriptors, sources.published, sources.snapshots = nil, nil, nil, nil
	sources.extensionArtifacts, sources.coreExtensions = nil, nil
	sources.budget.metadata.inputs = nil
	sources.budget.metadata.retained = 0
	sources.budget.metadata.issues, sources.budget.metadata.reported = nil, nil
}

func (r *resolution) fileModel(filename string) (*effectiveModel, error) {
	key := fileModelPrefix + filename
	if model := r.models[key]; model != nil {
		return model, nil
	}
	if r.loading[key] {
		return nil, fmt.Errorf("%w: %s", errModelCycle, filename)
	}
	if len(r.loading) >= r.options.MaxModelDepth {
		return nil, errResolutionBudget
	}
	source, err := r.sources.read(r.ctx, filename)
	if err != nil {
		return nil, err
	}
	r.loading[key] = true
	defer delete(r.loading, key)
	model := r.build(source, nil)
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	r.models[key] = model
	return model, nil
}

const mavenConfigDirectory = ".mvn"

// mavenDirectory owns the nearest invocation boundary for all .mvn inputs.
// An existing but empty nearer directory prevents fallback to an ancestor.
func (sources *projectSources) mavenDirectory(ctx context.Context) (string, error) {
	for directory := path.Dir(sources.options.Path); ; directory = path.Dir(directory) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		mvn := path.Join(directory, mavenConfigDirectory)
		info, err := fs.Stat(sources.fs, mvn)
		if errors.Is(err, fs.ErrNotExist) {
			if directory == "." {
				return "", nil
			}
			continue
		}
		if err != nil {
			return mvn, err
		}
		if !info.IsDir() {
			return mvn, fs.ErrInvalid
		}
		return mvn, nil
	}
}
