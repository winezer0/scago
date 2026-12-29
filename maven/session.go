package maven

import (
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

// moduleContext owns resolver policy derived after all selected models have been
// built. Effective models remain reusable descriptor facts; mediation only reads
// these module-local handler and management tables.
type moduleContext struct {
	model                 *effectiveModel
	artifactTypes         map[string]artifactType
	graphManagement       map[string]modelDependency
	managementOrder       []string
	conditionalManagement bool
	diagnostics           []inventory.Diagnostic
	selectionComplete     bool
}

type resolutionSession struct {
	modules           []*moduleContext
	diagnostics       []inventory.Diagnostic
	selectionComplete bool
}

// prepareSession runs once per entry/target hypothesis, before any module graph.
// Session transformations cannot be implemented as graph-construction side
// effects: a participant may affect modules preceding its declaring project.
func (r *resolution) prepareSession(models []*effectiveModel) resolutionSession {
	session := resolutionSession{selectionComplete: !hasIncompleteDiagnostic(r.sources.coreExtensions)}
	var participants []sessionExtension
	session.diagnostics = append(session.diagnostics, r.sources.coreExtensions...)
	for _, model := range models {
		types, issues, sessionIssues := r.projectExtensions(model)
		module := &moduleContext{model: model, artifactTypes: types, diagnostics: issues}
		session.modules = append(session.modules, module)
		participants = append(participants, sessionIssues...)
	}
	var osParticipants []sessionExtension
	for _, participant := range participants {
		session.diagnostics = append(session.diagnostics, participant.diagnostic)
		if participant.effect == extensionSessionInterpolation {
			osParticipants = append(osParticipants, participant)
		}
	}
	// Source selection precedes afterProjectsRead. Detection failure below is
	// a graph/session gap, not uncertainty about the already selected modules.
	session.selectionComplete = session.selectionComplete && !hasIncompleteDiagnostic(session.diagnostics)
	r.unknownSessionEffects = !session.selectionComplete
	for _, module := range session.modules {
		r.unknownSessionEffects = r.unknownSessionEffects || hasIncompleteDiagnostic(module.diagnostics)
	}
	if len(osParticipants) > 0 {
		r.osSession = r.prepareOSSession(models, osParticipants)
		session.diagnostics = append(session.diagnostics, r.osSession.diagnostics...)
	}
	r.prepareSessionViews(session.modules)
	entry := r.options.entry
	if entry == "" {
		entry = r.options.Path
	}
	scenario := ""
	if target := mavenversion.ScenarioFrom(r.ctx); target != nil {
		scenario = strings.Join(target.Conditions(), " && ")
	}
	for i := range session.diagnostics {
		session.diagnostics[i].Context = map[string]string{contextEntry: entry, contextScenario: scenario}
	}
	session.diagnostics = inventory.NormalizeDiagnostics(session.diagnostics)
	for _, module := range session.modules {
		// Derive module policy only after session-wide effects have been
		// discovered, including participants declared by later modules.
		module.graphManagement = module.artifactManagement()
		module.selectionComplete = session.selectionComplete && !hasIncompleteDiagnostic(module.diagnostics)
	}
	return session
}

// Repository models read earlier as parents/BOMs belong to the pre-session
// phase. Rebuild effective views even when an unverified participant only makes
// detected-property activation uncertain; frozen raw metadata remains shared.
func (r *resolution) prepareSessionViews(modules []*moduleContext) {
	if r.osSession == nil && !r.unknownSessionEffects {
		return
	}
	for key, model := range r.models {
		if model.filename == "" {
			delete(r.models, key)
		} else if r.osSession != nil {
			r.models[key] = r.osSession.transformModel(model)
		}
	}
	if r.osSession == nil {
		return
	}
	for _, module := range modules {
		module.model = r.osSession.transformModel(module.model)
	}
}
