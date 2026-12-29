package maven

import "strings"

func conditionalIdentity(dep Dependency) bool {
	return strings.Contains(dependencyKey(dep), "${")
}

// Identity proofs only reject disjoint possibilities. Correlations, unknown
// properties and lifecycle values remain conservative; actual reads still use
// the ordinary interpolator and request a replay when needed.
func (m *effectiveModel) identityCouldMatch(left, right Dependency, resolver bool) bool {
	left, right = artifactDefaults(left), artifactDefaults(right)
	for _, pair := range [][2]Field{{left.GroupID, right.GroupID}, {left.ArtifactID, right.ArtifactID}} {
		if !m.valuesCouldOverlap(text(pair[0]), text(pair[1])) {
			return false
		}
	}
	if resolver || strings.Contains(text(left.Type)+text(right.Type), "${") {
		return true
	}
	return text(left.Type) == text(right.Type) && m.valuesCouldOverlap(text(left.Classifier), text(right.Classifier))
}

func (m *effectiveModel) inheritedIdentityMatch(previous []modelDependency, conditional []int, value modelDependency) (int, bool) {
	if conditionalIdentity(value.value) {
		for i, candidate := range previous {
			if m.inheritedIdentitiesEqual(candidate, value) {
				return i, true
			}
		}
		return 0, false
	}
	for _, i := range conditional {
		if m.inheritedIdentitiesEqual(previous[i], value) {
			return i, true
		}
	}
	return 0, false
}

func (m *effectiveModel) inheritedIdentitiesEqual(left, right modelDependency) bool {
	if !m.identityCouldMatch(left.value, right.value, false) {
		return false
	}
	return m.dependencyKey(left.value) == m.dependencyKey(right.value)
}

func (dep modelDependency) managedIdentityCouldMatch(query Dependency, resolver bool) bool {
	if dep.managedKey == nil {
		return true
	}
	return dep.managedKey.model.identityCouldMatch(dep.value, query, resolver)
}

func (dep modelDependency) resolveManagedIdentity() modelDependency {
	if dep.managedKey == nil {
		return dep
	}
	owner := dep.managedKey
	dep.managedKey = nil
	dep = owner.model.interpolateDependency(dep, dependencyIdentityFields, false)
	if owner.session != nil {
		dictionary := effectiveModel{properties: owner.session.properties}
		for _, field := range []dependencyOSField{{fieldGroup, &dep.value.GroupID}, {fieldArtifact, &dep.value.ArtifactID}, {fieldClassifier, &dep.value.Classifier}} {
			owner.session.transformField(&dep, field, &dictionary)
		}
	}
	return dep
}
