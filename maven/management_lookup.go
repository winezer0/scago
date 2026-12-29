package maven

import "strconv"

// Unresolved expressions from different BOMs can have identical syntax and
// different defining properties. Their storage identities must stay distinct
// until a consumer resolves and compares the actual Maven conflict keys.
func managementStorageKey(value Dependency, conditional bool, position int) string {
	key := dependencyKey(value)
	if conditional {
		key += "\x00" + strconv.Itoa(position)
	}
	return key
}

// lookupManagement preserves declaration/import precedence even when a key
// remains conditional. A completed result can never publish a provisional
// match: resolving a needed key requests the existing scenario replay.
func (m *effectiveModel) lookupManagement(query Dependency) (modelDependency, bool) {
	key := dependencyKey(query)
	if !m.conditionalManagement {
		entry, ok := m.management[key]
		if !ok {
			return modelDependency{}, false
		}
		return entry.dependency(), true
	}
	for _, candidate := range m.managementOrder {
		entry := m.management[candidate]
		if candidate == key {
			return entry.dependency(), true
		}
		view := entry.declarationView()
		if view.managedKey == nil || !view.managedIdentityCouldMatch(query, false) {
			continue
		}
		dep := entry.dependency().resolveManagedIdentity()
		if dependencyKey(dep.value) == key {
			return dep, true
		}
	}
	return modelDependency{}, false
}

func (m *moduleContext) lookupGraphManagement(query Dependency) (modelDependency, bool) {
	key := dependencyKey(query)
	if !m.conditionalManagement {
		dep, ok := m.graphManagement[key]
		return dep, ok
	}
	var result modelDependency
	found := false
	for _, candidate := range m.managementOrder {
		dep := m.graphManagement[candidate]
		if candidate != key {
			if dep.managedKey == nil || !dep.managedIdentityCouldMatch(query, true) {
				continue
			}
			dep = dep.resolveManagedIdentity()
			dep.value, dep.typeEvidence = m.artifactDependency(dep.value)
			if dependencyKey(dep.value) != key {
				continue
			}
		}
		if found {
			result = mergeArtifactManagement(result, dep)
		} else {
			result, found = dep, true
		}
	}
	return result, found
}
