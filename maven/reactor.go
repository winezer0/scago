package maven

import (
	"errors"
	"reflect"

	"github.com/winezer0/scago/inventory"
)

const maxReactorPasses = 32

// reactorSource indexes selected source models, never provisional effective
// models. Duplicate GAVs remain explicit and cannot be resolved by module order.
type reactorSource struct {
	artifact  Artifact
	filename  string
	ambiguous bool
}

func (r *resolution) resetModels() {
	r.models = map[string]*effectiveModel{}
	r.loading = map[string]bool{}
}

func (r *resolution) discover(entry string) ([]*effectiveModel, error) {
	r.discovering = true
	var planned []*effectiveModel
	stable := false
	for pass := 0; pass < maxReactorPasses; pass++ {
		r.resetModels()
		r.discoveryDiagnostics = nil
		r.selectedInputs = map[string]bool{}
		roots, err := r.discoverModules(entry)
		if err != nil {
			return nil, err
		}
		planned = roots
		next := reactorIndex(roots)
		stable = reflect.DeepEqual(r.reactor, next)
		r.reactor = next
		if stable {
			break
		}
	}
	if !stable {
		// A changing source index cannot authorize any order-dependent lookup.
		r.reactor = map[string]reactorSource{}
		r.discoveryDiagnostics = append(r.discoveryDiagnostics, diagnostic(diagnosticResolutionLimit, resolutionLimitMessage, entry))
	}
	r.discovering = false
	r.selectionIssues = nil
	r.selectionProfiles = map[string]map[string]profileSelection{}
	for _, model := range planned {
		r.selectionIssues = append(r.selectionIssues, model.diagnostics...)
		r.selectionProfiles[model.filename] = model.profileSelections
	}
	r.resetModels()
	roots := make([]*effectiveModel, 0, len(planned))
	for _, plan := range planned {
		model, err := r.fileModel(plan.filename)
		if err != nil {
			return nil, err
		}
		roots = append(roots, model)
		if r.reactor[model.artifact.gav()].ambiguous {
			r.discoveryDiagnostics = append(r.discoveryDiagnostics, diagnostic(diagnosticReactorAmbiguous, reactorAmbiguousMessage, model.filename))
		}
	}
	return roots, nil
}

func reactorIndex(models []*effectiveModel) map[string]reactorSource {
	index := map[string]reactorSource{}
	for _, model := range models {
		if !model.artifact.valid() {
			continue
		}
		key := model.artifact.gav()
		source := reactorSource{artifact: model.artifact, filename: model.filename}
		if previous, exists := index[key]; exists && previous.filename != model.filename {
			source.filename, source.ambiguous = "", true
		}
		index[key] = source
	}
	return index
}

func (r *resolution) loadReactor(source reactorSource) (*effectiveModel, []inventory.Diagnostic) {
	if source.ambiguous {
		return nil, []inventory.Diagnostic{diagnostic(diagnosticReactorAmbiguous, reactorAmbiguousMessage, source.artifact.gav())}
	}
	model, err := r.fileModel(source.filename)
	if err != nil {
		if errors.Is(err, errResolutionBudget) {
			return nil, []inventory.Diagnostic{budgetDiagnostic(source.filename)}
		}
		if errors.Is(err, errModelCycle) {
			return nil, []inventory.Diagnostic{diagnostic(diagnosticModelCycle, modelCycleMessage, source.filename)}
		}
		return nil, []inventory.Diagnostic{diagnostic(diagnosticModuleUnavailable, moduleUnavailableMessage, source.filename)}
	}
	if !artifactMatches(model.artifact, source.artifact) {
		return nil, []inventory.Diagnostic{diagnostic(diagnosticInvalidModel, invalidModelMessage, source.filename)}
	}
	return model, nil
}
