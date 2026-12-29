package maven

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

var errModelCycle = errors.New(modelCycleMessage)

type modelDependency struct {
	managedVersion         *managedInterpolation
	managedKey             *managedInterpolation
	propertyEvidence       map[string][]inventory.Reference
	value                  Dependency
	rawVersion, rawScope   string
	resolvedScope          string
	reference              inventory.Reference
	management             []inventory.Reference
	rawType, rawClassifier string
	typeEvidence           []inventory.Reference
	relocations            []artifactRelocation
	aliasFrom              Artifact
}

type effectiveModel struct {
	scenario               string
	artifact               Artifact
	filename               string
	reference              inventory.Reference
	properties             map[string]*modelProperty
	projectProperties      map[string]*modelProperty
	systemProperties       map[string]*modelProperty
	dependencies, managed  []modelDependency
	management             map[string]*managementEntry
	managementOrder        []string
	conditionalManagement  bool
	pendingManagement      []managementDemand
	pendingExtensions      []extensionDemand
	modules                []Field
	repositories           []mavenrepo.Repository
	repositoryDeclarations []repositoryDeclaration
	repositoryEnabled      bool
	diagnostics            []inventory.Diagnostic
	extensions             []modelExtension
	packaging              string
	relocation             *Coordinate
	profileSelections      map[string]profileSelection
	profileSources         map[string]inventory.Reference
	descriptorOnly         bool
	sessionPrepared        bool
}

type resolution struct {
	ctx                   context.Context
	sources               *projectSources
	options               ResolveOptions
	models                map[string]*effectiveModel
	loading               map[string]bool
	reactor               map[string]reactorSource
	discovering           bool
	discoveryDiagnostics  []inventory.Diagnostic
	selectedInputs        map[string]bool
	selectionIssues       []inventory.Diagnostic
	selectionProfiles     map[string]map[string]profileSelection
	osSession             *osSession
	unknownSessionEffects bool
	settingsModel         *effectiveModel
}

func newResolution(ctx context.Context, sources *projectSources, options ResolveOptions) *resolution {
	return &resolution{ctx: ctx, sources: sources, options: options, models: map[string]*effectiveModel{}, loading: map[string]bool{}, reactor: map[string]reactorSource{}, selectedInputs: map[string]bool{}}
}

func declarations(values []Dependency, ref inventory.Reference, section string) []modelDependency {
	result := make([]modelDependency, 0, len(values))
	for index, value := range values {
		record := ref
		record.NodeID = fmt.Sprintf("%s/%d", section, index)
		result = append(result, modelDependency{value: value, rawVersion: text(value.Version), rawScope: text(value.Scope), rawType: text(value.Type), rawClassifier: text(value.Classifier), reference: record})
	}
	return result
}

func (r *resolution) build(source *sourceModel, repositories []mavenrepo.Repository) *effectiveModel {
	pom := source.pom
	m := &effectiveModel{artifact: descriptorIdentity(pom), filename: source.filename, reference: source.reference,
		properties: propertyMap(pom.Properties, source.reference), dependencies: declarations(pom.Dependencies, source.reference, "dependencies"),
		managed: declarations(pom.Managed, source.reference, "dependencyManagement/dependencies"), modules: append([]Field(nil), pom.Modules...), repositories: append([]mavenrepo.Repository(nil), repositories...)}
	// Lifecycle participants may explicitly prefer project properties to user
	// properties. Preserve that scope instead of trying to undo an overlay.
	m.projectProperties = cloneProperties(m.properties)
	m.repositoryEnabled = r.options.AllowProjectRepositories
	if pom.Distribution != nil {
		m.relocation = pom.Distribution.Relocation
	}
	// Only descriptors built after afterProjectsRead see the injected repository
	// system properties. Selected source projects retain their model-build phase.
	if source.filename == "" && r.osSession != nil {
		m.systemProperties = r.osSession.properties
	}
	m.builtinProperties(Artifact{})
	for _, repo := range pom.Repositories {
		m.addRepository(repo, false)
	}
	r.applyProfiles(m, pom.Profiles)
	r.applySettingsProfiles(m)
	r.userProperties(m)
	m.resolveRepositories(false)
	m.artifact.Group, m.artifact.Name, m.artifact.Version = m.expand(m.artifact.Group), m.expand(m.artifact.Name), m.expand(m.artifact.Version)
	var parent *effectiveModel
	if pom.Parent != nil && text(pom.Parent.ArtifactID) != "" {
		requested := Artifact{Group: m.expand(text(pom.Parent.GroupID)), Name: m.expand(text(pom.Parent.ArtifactID)), Version: m.expand(text(pom.Parent.Version))}
		parent = r.parent(m, pom.Parent, requested)
		if parent != nil {
			projectProperties := cloneProperties(parent.projectProperties)
			for key, value := range m.projectProperties {
				projectProperties[key] = value
			}
			m.projectProperties = projectProperties
			properties := cloneProperties(parent.properties)
			for key, value := range m.properties {
				properties[key] = value
			}
			m.properties = properties
			m.repositories = mergeRepositories(m.repositories, parent.repositories)
			m.diagnostics = append(m.diagnostics, parent.diagnostics...)
			if text(pom.GroupID) == "" {
				m.artifact.Group = parent.artifact.Group
			}
			if text(pom.Version) == "" {
				m.artifact.Version = parent.artifact.Version
			}
		}
	}
	parentArtifact := Artifact{}
	if parent != nil {
		parentArtifact = parent.artifact
	}
	m.builtinProperties(parentArtifact)
	r.userProperties(m)
	m.resolveRepositories(true)
	m.packaging = m.expand(text(pom.Packaging))
	m.artifact.Group, m.artifact.Name, m.artifact.Version = m.expand(m.artifact.Group), m.expand(m.artifact.Name), m.expand(m.artifact.Version)
	m.builtinProperties(parentArtifact)
	r.userProperties(m)
	var inheritedDependencies, inheritedManagement []modelDependency
	if parent != nil {
		inheritedDependencies, inheritedManagement = parent.dependencies, parent.managed
		m.inheritManagementDemands(parent.pendingManagement)
	}
	m.dependencies = m.inheritDependencies(m.dependencies, inheritedDependencies)
	m.managed = m.inheritDependencies(m.managed, inheritedManagement)
	r.checkExtensions(m, pom.Additional, "")
	if parent != nil {
		m.inheritExtensionDemands(parent.pendingExtensions)
		m.inheritExtensions(parent.extensions)
	} else {
		m.inheritExtensions(nil)
	}
	// BOM imports do not supply project properties or module paths. Defer them
	// until the selected reactor sources have a stable, unambiguous index.
	if !r.discovering {
		r.management(m)
	}
	if scenario := mavenversion.ScenarioFrom(r.ctx); scenario != nil {
		m.scenario = strings.Join(scenario.Conditions(), " && ")
	}
	return m
}

func cloneProperties(values map[string]*modelProperty) map[string]*modelProperty {
	result := make(map[string]*modelProperty, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

func (r *resolution) userProperties(m *effectiveModel) {
	for key, value := range r.options.Environment.Properties {
		reference := sourceReference(inventory.FlagMavenEnvironment, r.options.Origin.ConfigFingerprint, r.options.Origin)
		reference.Kind, reference.NodeID = inventory.EvidenceConfiguration, userPropertyPrefix+key
		m.properties[key] = &modelProperty{value: value, evidence: reference}
	}
}

func (r *resolution) parent(owner *effectiveModel, declaration *Parent, requested Artifact) *effectiveModel {
	relativeBudget := false
	relative := text(declaration.RelativePath)
	if !declaration.RelativePath.Present {
		relative = "../pom.xml"
	}
	if filename, ok := relativePOM(owner.filename, relative); ok && owner.filename != "" {
		candidate, err := r.fileModel(filename)
		if err == nil && artifactMatches(candidate.artifact, requested) {
			return candidate
		}
		if errors.Is(err, errModelCycle) {
			owner.diagnostics = append(owner.diagnostics, diagnostic(diagnosticModelCycle, modelCycleMessage, owner.reference.Location.Path))
			return nil
		}
		if errors.Is(err, errResolutionBudget) {
			relativeBudget = true
		}
	}
	parent, diagnostics := r.load(requested, owner.repositories)
	owner.diagnostics = append(owner.diagnostics, diagnostics...)
	if parent == nil && relativeBudget {
		owner.diagnostics = append(owner.diagnostics, budgetDiagnostic(owner.filename))
	}
	return parent
}

func artifactMatches(candidate, requested Artifact) bool {
	if candidate.Group != requested.Group || candidate.Name != requested.Name {
		return false
	}
	if candidate.Version == requested.Version || candidate.Version == baseVersion(requested.Version) {
		return true
	}
	if !mavenversion.IsHardRequirement(requested.Version) {
		return false
	}
	constraint, err := mavenversion.ParseConstraints([]string{requested.Version})
	return err == nil && constraint.Matches(candidate.Version)
}

func (r *resolution) load(requested Artifact, repositories []mavenrepo.Repository) (*effectiveModel, []inventory.Diagnostic) {
	return r.loadModel(requested, repositories, false)
}

// A descriptor probe can accept a literal-identity raw POM without activating
// its model. Full consumers always revalidate and build through the same path.
func (r *resolution) loadModel(requested Artifact, repositories []mavenrepo.Repository, probe bool) (*effectiveModel, []inventory.Diagnostic) {
	if err := r.ctx.Err(); err != nil {
		return nil, nil
	}
	if mavenversion.IsHardRequirement(requested.Version) {
		version, err := r.selectVersion([]versionRequirement{{version: requested.Version, artifact: requested, repositories: repositories}})
		if err != nil {
			return nil, []inventory.Diagnostic{diagnostic(diagnosticVersionConflict, versionConflictMessage, requested.gav())}
		}
		requested.Version = version
	}
	if source, exists := r.reactor[requested.gav()]; exists {
		return r.loadReactor(source)
	}
	repository := r.repository(repositories)
	key := descriptorKey(requested, repository)
	if m := r.models[key]; m != nil {
		return m, nil
	}
	if r.loading[key] {
		return nil, []inventory.Diagnostic{diagnostic(diagnosticModelCycle, modelCycleMessage, requested.gav())}
	}
	if len(r.loading) >= r.options.MaxModelDepth || !r.sources.budget.admitModel(key) {
		return nil, []inventory.Diagnostic{diagnostic(diagnosticResolutionLimit, resolutionLimitMessage, requested.gav())}
	}
	r.loading[key] = true
	defer delete(r.loading, key)
	var accepted *effectiveModel
	result, err := r.sources.descriptor(r.ctx, repository, requested, func(pom POM, artifact Artifact, snapshot string) error {
		ref := sourceReference(artifact.gav(), snapshot, r.options.Origin)
		if probe && !potentialRelocation(pom) {
			err := validateDescriptor(pom, artifact)
			if err == nil {
				accepted = &effectiveModel{artifact: descriptorIdentity(pom), reference: ref, descriptorOnly: true}
				return nil
			}
			if !errors.Is(err, errUnresolvedDescriptor) {
				return err
			}
		}
		model := r.build(&sourceModel{pom: pom, reference: ref}, repositories)
		if !artifactMatches(model.artifact, artifact) {
			for _, issue := range model.diagnostics {
				if issue.Code == diagnosticResolutionLimit {
					return errResolutionBudget
				}
			}
			return invalidMetadata()
		}
		accepted = model
		return nil
	})
	if err != nil {
		if r.ctx.Err() != nil {
			return nil, nil
		}
		return nil, []inventory.Diagnostic{diagnostic(inventory.MetadataUnavailable, metadataUnavailableMessage, requested.gav())}
	}
	// Validation can build a provisional effective model before the repository
	// admits the descriptor. A failed admission/fallback must never commit that
	// callback side effect or replace accepted snapshot evidence with empty data.
	if result.POM == nil || accepted == nil {
		return nil, result.Diagnostics
	}
	accepted.reference.InputSnapshot = result.SHA256
	accepted.reference.Location.Snapshot = result.SHA256
	accepted.diagnostics = append(accepted.diagnostics, result.Diagnostics...)
	if !accepted.descriptorOnly {
		r.models[key] = accepted
	}
	return accepted, nil
}

// Inheritance is child dominant, with optional presence and exclusion union.
// Declaration management never injects optional; transitive management can
// override versions/scopes only after the owner's eligibility is established.
func mergeDependency(dominant, fallback modelDependency, override bool) modelDependency {
	value := dominant
	if !value.value.Version.Present || text(value.value.Version) == "" || override && text(fallback.value.Version) != "" {
		value.value.Version = fallback.value.Version
		value.managedVersion = fallback.managedVersion
		value = value.replacePropertyEvidence(fieldVersion, fallback.propertyEvidence[fieldVersion])
	}
	if !value.value.Scope.Present || text(value.value.Scope) == "" || override && text(fallback.value.Scope) != "" {
		value.value.Scope = fallback.value.Scope
		value = value.replacePropertyEvidence(fieldScope, fallback.propertyEvidence[fieldScope])
	}
	value.value.Exclusions = append([]Coordinate(nil), dominant.value.Exclusions...)
	for _, exclusion := range fallback.value.Exclusions {
		found := false
		for _, existing := range value.value.Exclusions {
			found = found || text(existing.GroupID) == text(exclusion.GroupID) && text(existing.ArtifactID) == text(exclusion.ArtifactID)
		}
		if !found {
			value.value.Exclusions = append(value.value.Exclusions, exclusion)
			value = value.addPropertyEvidence(fieldExclusions, fallback.propertyEvidence[fieldExclusions])
		}
	}
	return value
}

func (m *effectiveModel) inheritDependencies(child, parent []modelDependency) []modelDependency {
	result := make([]modelDependency, 0, len(child)+len(parent))
	positions := map[string]int{}
	var conditional []int
	for _, value := range append(append([]modelDependency(nil), child...), parent...) {
		observed := m.interpolateDependency(value, dependencyIdentityFields, true)
		key := dependencyKey(observed.value)
		index, ok := positions[key]
		if !ok {
			index, ok = m.inheritedIdentityMatch(result, conditional, observed)
		}
		if ok {
			optional := result[index].value.Optional
			result[index] = mergeDependency(result[index], value, false)
			if !optional.Present {
				result[index].value.Optional = value.value.Optional
				result[index] = result[index].replacePropertyEvidence(fieldOptional, value.propertyEvidence[fieldOptional])
			}
			continue
		}
		positions[key] = len(result)
		if conditionalIdentity(observed.value) {
			conditional = append(conditional, len(result))
		}
		result = append(result, value)
	}
	return result
}

// Compare effective variant identities without rewriting the raw declaration.
// Versions and scopes still interpolate in the consuming model afterwards.
func (m *effectiveModel) dependencyKey(value Dependency) string {
	value.GroupID.Value = m.expand(text(value.GroupID))
	value.ArtifactID.Value = m.expand(text(value.ArtifactID))
	value.Type.Value = m.expand(text(value.Type))
	value.Classifier.Value = m.expand(text(value.Classifier))
	return dependencyKey(value)
}

func (r *resolution) management(m *effectiveModel) {
	m.management = map[string]*managementEntry{}
	m.conditionalManagement = false
	var imports []modelDependency
	for _, declaration := range m.managed {
		dep := m.expandDependencyFields(declaration, false)
		dep.managedVersion = &managedInterpolation{model: m}
		if text(dep.value.Scope) == scopeImport {
			dep = m.interpolateDependency(dep, dependencyIdentityFields, false)
			imports = append(imports, dep.resolveManagedVersion())
			continue
		}
		if conditionalIdentity(dep.value) {
			dep.managedKey = dep.managedVersion
			m.conditionalManagement = true
		}
		key := managementStorageKey(dep.value, dep.managedKey != nil, len(m.managementOrder))
		if _, exists := m.management[key]; !exists {
			m.management[key] = &managementEntry{declaration: &dep}
			m.managementOrder = append(m.managementOrder, key)
		}
	}
	for _, dep := range imports {
		bom, issues := r.load(dependencyArtifact(dep.value), m.repositories)
		m.diagnostics = append(m.diagnostics, issues...)
		if bom == nil {
			continue
		}
		m.diagnostics = append(m.diagnostics, bom.diagnostics...)
		m.importManagementDemands(bom)
		importEvidence := dep.dependencyEvidence()
		for _, key := range bom.managementOrder {
			entry := bom.management[key]
			storageKey := managementStorageKey(entry.raw(), conditionalIdentity(entry.raw()), len(m.managementOrder))
			if _, exists := m.management[storageKey]; exists {
				continue
			}
			m.management[storageKey] = &managementEntry{imported: entry, evidence: importEvidence}
			m.conditionalManagement = m.conditionalManagement || conditionalIdentity(entry.raw())
			m.managementOrder = append(m.managementOrder, storageKey)
		}
	}
}
