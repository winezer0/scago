package maven

import (
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

const (
	diagnosticRelocationCycle   = "mvn_relocation_cycle"
	diagnosticRelocationInvalid = "mvn_relocation_invalid"
	relocationCycleMessage      = "Cyclic Maven artifact relocation; the dependency descriptor could not be resolved."
	relocationInvalidMessage    = "Maven artifact relocation has an unresolved or invalid target coordinate."
	relocationSection           = "distributionManagement/relocation"
)

type artifactRelocation struct {
	from, to Artifact
	evidence []inventory.Reference
}

type dependencyDescriptor struct {
	artifact    Artifact
	model       *effectiveModel
	diagnostics []inventory.Diagnostic
	relocations []artifactRelocation
}

// describe follows consumer redirects only. Parent/BOM loads and source reactor
// models retain their own identity, matching Maven's model/descriptor boundary.
// Each hop shares raw-resource caching and model admissions with the resolution.
func (r *resolution) describe(artifact Artifact, repositories []mavenrepo.Repository, seen map[string]bool) dependencyDescriptor {
	result := dependencyDescriptor{artifact: artifact}
	if seen == nil {
		seen = map[string]bool{}
	}
	for r.ctx.Err() == nil {
		if mavenversion.IsHardRequirement(result.artifact.Version) {
			version, err := r.selectVersion([]versionRequirement{{version: result.artifact.Version, artifact: result.artifact, repositories: repositories}})
			if err != nil {
				result.diagnostics = append(result.diagnostics, diagnostic(diagnosticVersionConflict, versionConflictMessage, result.artifact.gav()))
				return result
			}
			result.artifact.Version = version
		}
		if !result.artifact.valid() {
			return result
		}
		if seen[result.artifact.gav()] {
			result.diagnostics = append(result.diagnostics, diagnostic(diagnosticRelocationCycle, relocationCycleMessage, result.artifact.gav()))
			return result
		}
		if len(seen) >= r.options.MaxModelDepth {
			result.diagnostics = append(result.diagnostics, budgetDiagnostic(result.artifact.gav()))
			return result
		}
		seen[result.artifact.gav()] = true
		model, issues := r.loadModel(result.artifact, repositories, true)
		result.diagnostics = append(result.diagnostics, issues...)
		if model == nil {
			return result
		}
		if model.relocation == nil || model.filename != "" {
			result.model = model
			return result
		}
		result.diagnostics = append(result.diagnostics, model.diagnostics...)
		target, propertyEvidence := relocatedArtifact(result.artifact, model)
		if !target.valid() {
			result.diagnostics = append(result.diagnostics, diagnostic(diagnosticRelocationInvalid, relocationInvalidMessage, result.artifact.gav()))
			return result
		}
		ref := model.reference
		ref.NodeID = relocationSection
		result.relocations = append(result.relocations, artifactRelocation{result.artifact, target, appendReferences([]inventory.Reference{ref}, propertyEvidence)})
		result.artifact = target
	}
	return result
}

func potentialRelocation(pom POM) bool {
	// Maven ModelMerger deliberately omits relocation from distribution merges,
	// both during parent inheritance and profile injection. Profile properties
	// may still interpolate a relocation declared on the descriptor itself.
	return pom.Distribution != nil && pom.Distribution.Relocation != nil
}

func relocatedArtifact(original Artifact, model *effectiveModel) (Artifact, []inventory.Reference) {
	target := original
	var evidence []inventory.Reference
	for _, field := range []struct {
		raw   Field
		value *string
	}{
		{model.relocation.GroupID, &target.Group}, {model.relocation.ArtifactID, &target.Name}, {model.relocation.Version, &target.Version},
	} {
		if text(field.raw) != "" {
			resolved, references := model.expandWithEvidence(text(field.raw))
			*field.value = resolved
			evidence = appendReferences(evidence, references)
		}
	}
	return target, evidence
}

// canonicalDependency precedes conflict identity selection. Raw declaration
// text remains untouched; each incoming edge carries its own redirect proof.
func (r *resolution) canonicalDependency(root *moduleContext, owner *graphNode, dep modelDependency, forced map[string]string) (modelDependency, dependencyDescriptor) {
	artifact := dependencyArtifact(dep.value)
	if text(dep.value.Scope) == scopeSystem {
		return dep, dependencyDescriptor{artifact: artifact}
	}
	if version, ok := forced[dependencyKey(dep.value)]; ok && mavenversion.IsHardRequirement(artifact.Version) {
		artifact.Version = version
	}
	seen := map[string]bool{}
	descriptor := r.describe(artifact, owner.model.repositories, seen)
	var constraint Field
	for len(descriptor.relocations) > 0 {
		dep.value.Coordinate = artifactCoordinate(descriptor.artifact)
		dep.relocations = descriptor.relocations
		// A version-only redirect disables subsequent version management. A new
		// GA is processed under the consuming graph's target management instead.
		if owner.depth == 0 || artifact.Group == descriptor.artifact.Group && artifact.Name == descriptor.artifact.Name {
			break
		}
		root.demandGraphManagement(dep.value)
		management, ok := root.lookupGraphManagement(dep.value)
		if !ok {
			break
		}
		management = management.resolveManagedVersion()
		dep.management = append(dep.management, management.reference)
		dep.management = append(dep.management, management.management...)
		dep = mergeDependency(dep, management, true)
		if text(management.value.Scope) != "" {
			dep.resolvedScope = text(management.value.Scope)
			dep.value.Scope.Value = deriveScope(owner.scope, dep.resolvedScope)
		}
		target := dependencyArtifact(dep.value)
		if mavenversion.IsHardRequirement(target.Version) {
			if selected, exists := forced[dependencyKey(dep.value)]; exists {
				target.Version = selected
			}
		}
		if target.gav() == descriptor.artifact.gav() {
			break
		}
		next := r.describe(target, owner.model.repositories, seen)
		constraint = Field{}
		if len(next.relocations) == 0 && mavenversion.IsHardRequirement(text(management.value.Version)) {
			constraint = management.value.Version
		}
		next.relocations = append(descriptor.relocations, next.relocations...)
		next.diagnostics = append(descriptor.diagnostics, next.diagnostics...)
		artifact, descriptor = target, next
	}
	if constraint.Present {
		dep.value.Version = constraint
	}
	return dep, descriptor
}
