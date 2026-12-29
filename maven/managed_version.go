package maven

import "github.com/winezer0/scago/inventory"

// managementEntry shares an immutable imported declaration within one
// hypothesis. Import provenance is materialized only by an actual consumer,
// rather than copying every BOM entry at every level of the import chain.
type managementEntry struct {
	declaration *modelDependency
	imported    *managementEntry
	evidence    []inventory.Reference
}

func (entry *managementEntry) raw() Dependency {
	if entry == nil {
		return Dependency{}
	}
	return entry.declarationView().value
}

// declarationView borrows immutable semantic fields. Only dependency
// materializes the consuming import chain's owned provenance.
func (entry *managementEntry) declarationView() *modelDependency {
	for entry.imported != nil {
		entry = entry.imported
	}
	return entry.declaration
}

func (entry *managementEntry) dependency() modelDependency {
	if entry.imported == nil {
		return *entry.declaration
	}
	value := entry.imported.dependency()
	value.management = append(append([]inventory.Reference(nil), value.management...), entry.evidence...)
	return value
}

// managedInterpolation binds interpolation to the defining effective model, not the
// importer. It belongs to one hypothesis and is never cached across resolutions.
// Session properties run only after model interpolation, as for declarations.
type managedInterpolation struct {
	model   *effectiveModel
	session *osSession
}

// resolveManagedVersion reads a selected management value. Building management
// keys must not explore conditional versions of entries no dependency consumes.
func (dep modelDependency) resolveManagedVersion() modelDependency {
	pending := dep.managedVersion
	if pending == nil {
		return dep
	}
	dep.managedVersion = nil
	value, evidence := pending.model.expandWithEvidence(text(dep.value.Version))
	dep.value.Version.Value = value
	dep = dep.addPropertyEvidence(fieldVersion, evidence)
	if pending.session != nil {
		dictionary := &effectiveModel{properties: pending.session.properties}
		pending.session.transformField(&dep, dependencyOSField{fieldVersion, &dep.value.Version}, dictionary)
	}
	return dep
}
