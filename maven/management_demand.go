package maven

import (
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

const managementActivationDeferredMessage = "Maven profile activation is unknown; its literal dependency management is evaluated only when consumed."

// managementDemand belongs to one hypothesis. A literal management key can be
// indexed without deciding whether its profile exists. Its first consumer asks
// the existing explorer to replay; no provisional model is ever published.
type managementDemand struct {
	dependency                     Dependency
	activation                     *mavenversion.ConditionalProperty[bool]
	imported                       bool
	versionShadowed, scopeShadowed bool
}

// Imports and computed identities may supply arbitrary management keys. They
// remain eager until their absence can be proved without losing a candidate.
func deferManagement(dependencies []Dependency) bool {
	for _, dep := range dependencies {
		if text(dep.Scope) == scopeImport {
			return false
		}
		for _, field := range []Field{dep.GroupID, dep.ArtifactID, dep.Type, dep.Classifier, dep.Scope} {
			if strings.Contains(text(field), "${") {
				return false
			}
		}
	}
	return true
}

func (m *effectiveModel) managementProfileReady(profile modelProfile, gate *mavenversion.ConditionalProperty[bool]) bool {
	ready, known := profileGateState(gate)
	if !known {
		for _, dep := range profile.Managed {
			m.pendingManagement = append(m.pendingManagement, managementDemand{dependency: dep, activation: gate})
		}
		issue := diagnostic(inventory.DiagnosticProfileActivationUnknown, managementActivationDeferredMessage, m.reference.Location.Path)
		issue.Profile, issue.Category, issue.CoverageImpact = profile.ID, inventory.DiagnosticPolicy, inventory.CoverageNone
		m.diagnostics = append(m.diagnostics, issue)
	}
	return ready && known
}

func (m *effectiveModel) demandManagement(dep Dependency, eligibility bool) {
	if len(m.pendingManagement) == 0 {
		return
	}
	key := dependencyKey(dep)
	current, _ := m.lookupManagement(dep)
	existing := current.value
	for _, pending := range m.pendingManagement {
		affects := pending.affects(dep, existing, false)
		if eligibility {
			affects = !pending.scopeShadowed && text(dep.Scope) == "" && (text(pending.dependency.Scope) != "" || text(existing.Scope) != "")
		}
		if dependencyKey(pending.dependency) == key && affects {
			pending.activation.Read()
		}
	}
}

// Resolver aliases are module-local. A root's test-jar management must still be
// observed when a transitive declaration arrives as jar with classifier tests.
func (m *moduleContext) demandGraphManagement(dep Dependency) {
	if len(m.model.pendingManagement) == 0 {
		return
	}
	key := dependencyKey(dep)
	current, _ := m.lookupGraphManagement(dep)
	existing := current.value
	for _, pending := range m.model.pendingManagement {
		variant, _ := m.artifactDependency(pending.dependency)
		if dependencyKey(variant) == key && pending.affects(dep, existing, true) {
			pending.activation.Read()
		}
	}
}

// A declaration's explicit version cannot be replaced by model injection.
// Check the existing entry too: adding local management can hide a BOM entry,
// including its scope/exclusions even when the new entry only supplies a version.
func (p managementDemand) affects(dep, existing Dependency, override bool) bool {
	if !p.versionShadowed && (override || text(dep.Version) == "") && (text(p.dependency.Version) != "" || text(existing.Version) != "") {
		return true
	}
	if !p.scopeShadowed && (override || text(dep.Scope) == "") && (text(p.dependency.Scope) != "" || text(existing.Scope) != "") {
		return true
	}
	return len(p.dependency.Exclusions)+len(existing.Exclusions) > 0
}

// Child declarations mask inherited scalar fields, but not inherited exclusions.
// Only literal non-import identities establish this proof; ambiguous keys remain
// conservative. Every mask belongs to this consuming model, never its parent.
func (m *effectiveModel) inheritManagementDemands(parent []managementDemand) {
	if len(parent) == 0 {
		return
	}
	for _, pending := range parent {
		shadowed := false
		for _, declaration := range m.managed {
			if !deferManagement([]Dependency{declaration.value}) || dependencyKey(declaration.value) != dependencyKey(pending.dependency) {
				continue
			}
			shadowed = shadowed || pending.imported
			pending.versionShadowed = pending.versionShadowed || text(declaration.value.Version) != ""
			pending.scopeShadowed = pending.scopeShadowed || text(declaration.value.Scope) != ""
		}
		if !shadowed {
			m.pendingManagement = append(m.pendingManagement, pending)
		}
	}
}

// Local entries and earlier imports dominate an entire imported entry. A BOM's
// deferred key must be retained even when that key is absent from its draft map.
func (m *effectiveModel) importManagementDemands(bom *effectiveModel) {
	for _, pending := range bom.pendingManagement {
		if _, exists := m.management[dependencyKey(pending.dependency)]; exists {
			continue
		}
		pending.imported = true
		m.pendingManagement = append(m.pendingManagement, pending)
	}
}
