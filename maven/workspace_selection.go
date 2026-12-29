package maven

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

const (
	reasonEveryScenario       = "selected_in_every_target_scenario"
	reasonSomeScenarios       = "selected_in_completed_target_scenarios"
	reasonNoScenario          = "not_reachable_in_target_domain"
	reasonSelectionUnknown    = "selection_not_fully_explored"
	diagnosticModuleSelection = "mvn_module_selection"
	moduleSelectionMessage    = "Maven input %s is %s for entry %s: %s. Completed target conditions: %s. Causes: %s."
)

// moduleSelectionTrace contains only completed native resolutions. Neither
// provisional profile choices nor retained graph counts establish selection.
type moduleSelectionTrace struct {
	modules            []string
	conditions         map[string][]string
	completed          []string
	exhaustive         bool
	boundariesComplete bool
	profiles           map[string]map[string]profileSelection
	covered            map[string]bool
}

func (trace *moduleSelectionTrace) observe(r *resolution, boundariesComplete bool) {
	condition := strings.Join(mavenversion.ScenarioFrom(r.ctx).Conditions(), " && ")
	trace.completed = append(trace.completed, condition)
	if trace.profiles == nil {
		trace.profiles = map[string]map[string]profileSelection{}
	}
	for name, profiles := range r.selectionProfiles {
		trace.profiles[name+"\x00"+condition] = profiles
	}
	trace.boundariesComplete = trace.boundariesComplete && boundariesComplete && len(r.discoveryDiagnostics) == 0
	for name := range r.selectedInputs {
		trace.conditions[name] = append(trace.conditions[name], condition)
	}
}

func hasIncompleteDiagnostic(issues []inventory.Diagnostic) bool {
	return slices.ContainsFunc(issues, func(issue inventory.Diagnostic) bool { return issue.Incomplete() })
}

func (trace moduleSelectionTrace) selection(entry, name string) inventory.InputSelection {
	conditions := slices.Clone(trace.conditions[name])
	selection := inventory.InputSelection{Entry: entry, State: inventory.SelectionUnexplored, Reason: reasonSelectionUnknown}
	if len(conditions) > 0 {
		selection.State, selection.Reason = inventory.SelectionConditional, reasonSomeScenarios
		selection.Conditions = conditions
		if trace.exhaustive && len(conditions) == len(trace.completed) {
			selection.State, selection.Reason = inventory.SelectionActive, reasonEveryScenario
		}
	} else if trace.exhaustive && trace.boundariesComplete {
		selection.State, selection.Reason = inventory.SelectionInactive, reasonNoScenario
		selection.Conditions = slices.Clone(trace.completed)
	}
	slices.Sort(selection.Conditions)
	return selection
}

func (plan *workspacePlan) recordSelections(ctx context.Context, entry string, trace moduleSelectionTrace) bool {
	covered := map[string]bool{}
	plan.cover(entry, covered)
	for name := range trace.conditions {
		covered[name] = true
		if plan.inputs[name] == nil {
			plan.readInput(ctx, name)
		}
		if len(plan.inputIssues[name]) > 0 {
			trace.boundariesComplete = false
		}
	}
	trace.covered = covered
	plan.selectionTraces[entry] = trace
	for _, name := range plan.names() {
		if covered[name] && plan.inputs[name].Role != inventory.InputExcluded {
			selection := trace.selection(entry, name)
			if selection.State == inventory.SelectionInactive {
				selection.Reason = exclusionReason(plan.selectionCauses(entry, name))
			}
			plan.inputs[name].Selections = append(plan.inputs[name].Selections, selection)
		}
	}
	return trace.exhaustive && trace.boundariesComplete
}

// Diagnostics are a view of the same structured selection facts. A module used
// by another entry is never advertised globally as inactive.
func (plan *workspacePlan) publishSelectionDiagnostics(document *inventory.Document) {
	notices := map[string]bool{}
	for _, name := range plan.names() {
		input := plan.inputs[name]
		for _, selection := range input.Selections {
			if selection.State == inventory.SelectionActive || selection.State == inventory.SelectionInactive && input.Role != inventory.InputUnselected {
				continue
			}
			causes, evidence := selectionCauseDetails(plan.selectionCauses(selection.Entry, name), plan.moduleEvidence[name])
			document.Diagnostics = append(document.Diagnostics, inventory.Diagnostic{
				Code: diagnosticModuleSelection, POM: name, Ecosystem: Ecosystem,
				Message:  fmt.Sprintf(moduleSelectionMessage, name, selection.State, selection.Entry, selection.Reason, strings.Join(selection.Conditions, " || "), causes),
				Severity: inventory.DiagnosticSeverityInfo, Category: inventory.DiagnosticPolicy, CoverageImpact: inventory.CoverageNone,
				Evidence: evidence,
			})
			notices[selection.Entry] = true
		}
	}
	for i := range plan.analysis.Projects {
		project := &plan.analysis.Projects[i]
		if notices[project.Entry] {
			project.DiagnosticCodes = append(project.DiagnosticCodes, diagnosticModuleSelection)
			slices.Sort(project.DiagnosticCodes)
		}
	}
}
