package maven

// managedVersion binds interpolation to the defining effective model, not the
// importer. It belongs to one hypothesis and is never cached across resolutions.
// Session properties run only after model interpolation, as for declarations.
type managedVersion struct {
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
