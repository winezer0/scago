package maven

// preparePropagation reads only fields that can decide whether an external
// descriptor declaration reaches the consumer. Direct/source declarations keep
// the full model/session pipeline, including Maven's pre-participant validation.
func (m *effectiveModel) preparePropagation(dep modelDependency) (modelDependency, string) {
	observed := m.interpolateDependency(dep, dependencyAllFields, true)
	if reason := transitiveReason(observed.value); reason != "" {
		return observed, reason
	}
	value, evidence := m.expandWithEvidence(text(dep.value.Optional))
	dep.value.Optional.Value = value
	dep = dep.addPropertyEvidence(fieldOptional, evidence)
	if reason := transitiveReason(dep.value); reason != "" {
		return m.interpolateDependency(dep, dependencyAllFields, true), reason
	}
	value, evidence = m.expandWithEvidence(text(dep.value.Scope))
	dep.value.Scope.Value = value
	dep = dep.addPropertyEvidence(fieldScope, evidence)
	if reason := transitiveReason(dep.value); reason != "" {
		return m.interpolateDependency(dep, dependencyAllFields, true), reason
	}
	if value != "" {
		return dep, ""
	}
	// An absent scope can inherit a conditional managed scope. Its key is now
	// necessary, but its version and exclusions do not decide propagation.
	dep = m.interpolateDependency(dep, dependencyIdentityFields, false)
	m.demandManagement(dep.value, true)
	if management, ok := m.lookupManagement(dep.value); ok {
		dep.value.Scope = management.value.Scope
		dep = dep.replacePropertyEvidence(fieldScope, management.propertyEvidence[fieldScope])
	}
	if reason := transitiveReason(dep.value); reason != "" {
		return m.interpolateDependency(dep, dependencyAllFields, true), reason
	}
	return dep, ""
}
