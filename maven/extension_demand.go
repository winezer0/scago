package maven

import (
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

const extensionActivationDeferredMessage = "Maven profile activation is unknown; its build extension effects are evaluated only for selected project models."

// extensionDemand carries only model-builder effects. Dependency descriptors
// and BOMs never consume them; a selected project's own/ancestor declarations do.
type extensionDemand struct {
	extensions []modelExtension
	activation *mavenversion.ConditionalProperty[bool]
	inherited  bool
}

func profileExtensionEffects(profile modelProfile) bool {
	for _, extension := range profile.extensions {
		if extension.enabled.Present {
			return true
		}
	}
	return false
}

func (r *resolution) profileExtensions(m *effectiveModel, profile modelProfile, gate *mavenversion.ConditionalProperty[bool]) {
	extensions := r.extensionDeclarations(m, profile.extensions, profile.extensionError, profile.ID)
	if gate == nil || !profileExtensionEffects(profile) {
		m.extensions = append(m.extensions, extensions...)
		return
	}
	active, known := profileGateState(gate)
	if known {
		if active {
			m.extensions = append(m.extensions, extensions...)
		}
		return
	}
	m.pendingExtensions = append(m.pendingExtensions, extensionDemand{extensions: extensions, activation: gate})
	issue := diagnostic(inventory.DiagnosticProfileActivationUnknown, extensionActivationDeferredMessage, m.reference.Location.Path)
	issue.Profile, issue.Category, issue.CoverageImpact = profile.ID, inventory.DiagnosticPolicy, inventory.CoverageNone
	m.diagnostics = append(m.diagnostics, issue)
}

func (m *effectiveModel) inheritExtensionDemands(parent []extensionDemand) {
	for _, pending := range parent {
		pending.inherited = true
		m.pendingExtensions = append(m.pendingExtensions, pending)
	}
}

func (m *effectiveModel) demandExtensions() {
	for _, pending := range m.pendingExtensions {
		if m.extensionDemanded(pending) {
			pending.activation.Read()
		}
	}
}

func (m *effectiveModel) extensionDemanded(pending extensionDemand) bool {
	for _, extension := range pending.extensions {
		if !extension.enabled.Present {
			continue
		}
		if !pending.inherited || !strings.EqualFold(m.expand(text(extension.inherited)), "false") {
			return true
		}
	}
	return false
}
