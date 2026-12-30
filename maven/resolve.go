package maven

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

const (
	sourceRequired                 = "Maven source snapshot is required"
	defaultModelLimit              = 10000
	defaultGraphDepth              = 256
	maxMediationPasses             = 32
	diagnosticResolutionLimit      = "mvn_resolution_limit"
	diagnosticModelCycle           = "mvn_model_cycle"
	diagnosticDependencyCycle      = "mvn_dependency_cycle"
	diagnosticVersionConflict      = "mvn_version_requirements_unresolved"
	diagnosticMediationUnstable    = "mvn_mediation_unstable"
	diagnosticModuleUnavailable    = "mvn_module_unavailable"
	diagnosticPropertyUnresolved   = "mvn_property_unresolved"
	diagnosticUnsupportedExtension = "mvn_extension_not_executed"
	diagnosticInvalidModel         = "mvn_model_invalid"
	diagnosticReactorAmbiguous     = "mvn_reactor_ambiguous"
	resolutionLimitMessage         = "Maven resolution budget exhausted; coverage is incomplete."
	modelCycleMessage              = "Cyclic Maven parent or BOM import."
	dependencyCycleMessage         = "Cyclic Maven dependency; the cyclic edge was omitted."
	versionConflictMessage         = "No concrete Maven version satisfies the reachable requirements."
	mediationUnstableMessage       = "Maven mediation did not converge; unstable selections remain unresolved."
	moduleUnavailableMessage       = "A selected Maven module could not be read inside the supplied source snapshot."
	propertyUnresolvedMessage      = "A Maven property could not be resolved within the interpolation budget."
	unsupportedExtensionMessage    = "Maven build extensions are not executed; custom model behavior is unknown."
	invalidModelMessage            = "A Maven model section is invalid; its effects could not be resolved."
	reactorAmbiguousMessage        = "Multiple selected Maven source modules have the same GAV; no source was selected for this dependency."
	contextModule                  = inventory.ContextModule
	contextScenario                = inventory.ContextScenario
	contextScope                   = "maven_scope"
	contextEntry                   = inventory.ContextEntry
)

// VersionCatalog supplies published versions from explicit caller-owned sources.
// An unavailable catalog is an error; an available empty catalog is an empty slice.
// It must honor ctx and must not return audit policy candidates as published facts.
type VersionCatalog func(ctx context.Context, group, name string) ([]string, error)

// ResolveOptions freezes one project resolution. Options defines source evidence
// and per-POM bounds; Path selects the entry POM in sources (default pom.xml).
// Repository and Versions have no implicit host/network configuration. Project
// repository URLs are used only with explicit AllowProjectRepositories consent.
// Zero limits use bounded defaults; negative limits are configuration errors.
// Limits spans retained module/target graphs: raw node occurrences, distinct
// component identities (including projects), and effective/omitted dependency
// records. Discarded mediation/conditional drafts release graph reservations.
// MaxModels counts distinct attempted source paths and GAV/routing contexts,
// including failed/in-flight reads, across the entire call (default 10000).
// MaxModelDepth bounds active parent/BOM construction and nested module levels
// including the root (default 128). MaxGraphDepth bounds dependency edges from
// each project root (default 256); a terminal node at the bound is complete.
// Exploration applies independently to each entry's dependency exploration and
// each structural ownership probe. It is not a task-wide graph count. Effective
// values are recorded in the resolution context and configuration fingerprint.
type ResolveOptions struct {
	Options
	Repository  Repository
	Versions    VersionCatalog
	Environment inventory.MavenEnvironment
	// Settings contains external profile syntax, provenance and configuration
	// defaults. Profiles use this resolver's native conditional activation path.
	Settings                 *mavenrepo.SettingsDocument
	AllowProjectRepositories bool
	Limits                   inventory.Limits
	Exploration              inventory.MavenExplorationLimits
	MetadataLimits           inventory.MavenMetadataLimits
	MaxModels                int
	MaxModelDepth            int
	MaxGraphDepth            int
	// Workspace discovers independent POM entries throughout sources. Path must
	// be empty or "."; each reactor and target is resolved independently.
	Workspace         bool
	entry             string
	resolutionContext *inventory.ResolutionContext
}

// Resolve builds independent Maven module graphs, including effective models,
// recursive dependencies and native mediation, without invoking build tools or
// importing a scanner. sources is a caller-owned snapshot with relative paths.
// Known dependencies survive missing descriptors as partial inventory. Invalid
// root input/configuration and cancellation return errors and no result. Returned
// evidence belongs to the caller; no caches survive this call.
// Accepted raw models are frozen per routed resource/credential identity and
// revalidated in each hypothesis; effective models are never shared across them.
func Resolve(ctx context.Context, sources fs.FS, options ResolveOptions) (inventory.Result, error) {
	if sources == nil {
		return inventory.Result{}, fmt.Errorf(sourceRequired)
	}
	if err := ctx.Err(); err != nil {
		return inventory.Result{}, err
	}
	if options.Workspace {
		return resolveWorkspace(ctx, sources, options)
	}
	var err error
	options, err = prepareResolution(options)
	if err != nil {
		return inventory.Result{}, err
	}
	if options.Path == "" {
		options.Path = DefaultPath
	}
	shared := newProjectSources(sources, options)
	defer shared.release()
	data, err := readSnapshot(ctx, sources, options.Path, options.MaxBytes, shared.budget.metadata)
	if err != nil {
		if metadataFailure(err) {
			return shared.limitedResult(ctx, options)
		}
		return inventory.Result{}, err
	}
	options.Options, err = sourceOptions(data, options.Options)
	if err != nil {
		return inventory.Result{}, err
	}
	pom, err := Parse(ctx, data, options.Options)
	if err != nil {
		return inventory.Result{}, err
	}
	if text(pom.ArtifactID) == "" {
		return inventory.Result{}, fmt.Errorf("%w: project artifactId is required", ErrInvalidPOM)
	}
	targets, err := mavenversion.Targets(options.Environment.JDK, options.Environment.JDKPolicy)
	if err != nil {
		return inventory.Result{}, err
	}
	shared.options = options
	if _, err := shared.accept(options.Path, pom, data); err != nil {
		return shared.limitedResult(ctx, options)
	}
	shared.readCoreExtensions(ctx)
	if err := ctx.Err(); err != nil {
		return inventory.Result{}, err
	}
	if !shared.budget.admitModel(fileModelPrefix + options.Path) {
		return inventory.Result{}, errResolutionBudget
	}
	result, _, err := resolveGraphs(ctx, shared, options, targets)
	if err != nil {
		return inventory.Result{}, err
	}
	return shared.publishResources(result)
}

func prepareResolution(options ResolveOptions) (ResolveOptions, error) {
	if options.Settings != nil {
		settings, err := options.Settings.Interpolate(options.Environment.Properties)
		if err != nil {
			return options, err
		}
		if err := settings.Validate(); err != nil {
			return options, err
		}
		options.Settings = &settings
		options.Environment = options.Environment.Clone()
		options.Environment.Profiles = append(append([]string(nil), settings.ActiveProfiles...), options.Environment.Profiles...)
		if settings.Offline != nil && *settings.Offline {
			options.Repository.Offline = true
		}
	}
	options.MetadataLimits = options.MetadataLimits.Defaults()
	if err := options.MetadataLimits.Validate(); err != nil {
		return options, err
	}
	options.Exploration = options.Exploration.Defaults()
	if err := options.Exploration.Validate(); err != nil {
		return options, err
	}
	if err := options.Environment.Validate(); err != nil {
		return options, err
	}
	if options.MaxBytes < 0 || options.MaxDepth < 0 || options.MaxModels < 0 || options.MaxModelDepth < 0 || options.MaxGraphDepth < 0 || options.Limits.Nodes < 0 || options.Limits.Components < 0 || options.Limits.Edges < 0 || options.Repository.MaxBytes < 0 || options.Repository.MaxDepth < 0 || options.Repository.AttemptTimeout < 0 {
		return options, fmt.Errorf(invalidRepositoryOptions)
	}
	if err := options.Repository.Settings.Validate(); err != nil {
		return options, err
	}
	if options.Repository.LocalRepository != nil {
		if err := options.Repository.LocalRepository.Validate(); err != nil {
			return options, err
		}
	}
	if options.MaxModels == 0 {
		options.MaxModels = defaultModelLimit
	}
	if options.MaxGraphDepth == 0 {
		options.MaxGraphDepth = defaultGraphDepth
	}
	if options.MaxModelDepth == 0 {
		options.MaxModelDepth = defaultModelDepth
	}
	options.Limits = options.Limits.Defaults()
	options.Environment = options.Environment.Clone()
	return prepareContext(options)
}

func resolveGraphs(ctx context.Context, shared *projectSources, options ResolveOptions, targets []mavenversion.JDKTarget) (inventory.Result, moduleSelectionTrace, error) {
	trace := moduleSelectionTrace{conditions: map[string][]string{}, boundariesComplete: true}
	wrapper := shared.readWrapper(ctx)
	if err := ctx.Err(); err != nil {
		return inventory.Result{}, trace, err
	}
	graphs, conditions, err := mavenversion.Explore(mavenversion.WithTargetOS(ctx, options.Environment.OS), targets, options.Exploration, func(branch context.Context) (inventory.Document, error) {
		r := newResolution(branch, shared, options)
		roots, err := r.discover(options.Path)
		if err != nil {
			return inventory.Document{}, err
		}
		document := inventory.Document{Origin: options.Origin, Source: inventory.SourceGenerated, Resolution: options.resolutionContext}
		var allocations []*graphAllocation
		defer func() {
			if mavenversion.ScenarioFrom(branch).PendingCondition() != "" {
				for _, allocation := range allocations {
					allocation.release()
				}
			}
		}()
		session := r.prepareSession(roots)
		document.Diagnostics = append(document.Diagnostics, session.diagnostics...)
		selectionComplete := !hasIncompleteDiagnostic(r.selectionIssues) && session.selectionComplete
		for _, root := range session.modules {
			graph := r.mediate(root)
			// Model discovery excludes BOM/dependency graph gaps. Extension effects
			// still use the final role-aware verification, never raw declarations.
			selectionComplete = selectionComplete && graph.selectionComplete
			allocations = append(allocations, graph.allocation)
			if err := branch.Err(); err != nil {
				return inventory.Document{}, err
			}
			appendGraph(&document, graph, options)
		}
		if allocation := shared.appendWrapper(&document, wrapper); allocation != nil {
			allocations = append(allocations, allocation)
		}
		document.Diagnostics = append(document.Diagnostics, r.discoveryDiagnostics...)
		if mavenversion.ScenarioFrom(branch).PendingCondition() == "" {
			trace.observe(r, selectionComplete)
			for _, root := range roots {
				if !slices.Contains(trace.modules, root.filename) {
					trace.modules = append(trace.modules, root.filename)
				}
			}
		}
		return inventory.Normalize(document), nil
	})
	var limit *mavenversion.ScenarioLimitError
	if err != nil && !errors.As(err, &limit) {
		return inventory.Result{}, moduleSelectionTrace{}, err
	}
	document := inventory.Document{Origin: options.Origin, Source: inventory.SourceGenerated, Resolution: options.resolutionContext}
	for i, graph := range graphs {
		bindConditions(&graph, conditions[i], len(graphs) > 1 || limit != nil)
		appendDocument(&document, graph)
	}
	if limit != nil {
		document.Diagnostics = append(document.Diagnostics, limit.Diagnostic())
	}
	result, normalizeErr := inventory.NewResult(document, inventory.Execution{Status: inventory.StatusComplete})
	trace.exhaustive = limit == nil && len(graphs) > 0
	slices.Sort(trace.modules)
	return result, trace, normalizeErr
}

func appendDocument(to *inventory.Document, from inventory.Document) {
	to.Components = append(to.Components, from.Components...)
	to.ProjectComponents = append(to.ProjectComponents, from.ProjectComponents...)
	to.Nodes = append(to.Nodes, from.Nodes...)
	to.Graphs = append(to.Graphs, from.Graphs...)
	to.Relations = append(to.Relations, from.Relations...)
	to.Declarations = append(to.Declarations, from.Declarations...)
	to.Decisions = append(to.Decisions, from.Decisions...)
	to.Diagnostics = append(to.Diagnostics, from.Diagnostics...)
}

func bindConditions(document *inventory.Document, conditions []string, conditional bool) {
	if !conditional {
		return
	}
	value := strings.Join(conditions, " && ")
	for i := range document.Components {
		for j := range document.Components[i].Declarations {
			document.Components[i].Declarations[j].Conditions = []string{value}
		}
	}
	for i := range document.ProjectComponents {
		for j := range document.ProjectComponents[i].Declarations {
			document.ProjectComponents[i].Declarations[j].Conditions = []string{value}
		}
	}
	for i := range document.Declarations {
		document.Declarations[i].Conditions = []string{value}
	}
	// Conditions participate in declaration identity; reuse the contract's full
	// reference rebinding so relations and decisions cannot retain stale IDs.
	*document = inventory.WithOrigin(*document, document.Origin)
}
