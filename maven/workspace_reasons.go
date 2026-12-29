package maven

import (
	"fmt"
	"slices"
	"strings"

	"github.com/winezer0/scago/inventory"
)

const (
	reasonProfileDisabled          = "profile_explicitly_disabled"
	reasonProfileNotActivated      = "profile_not_activated"
	reasonProfileConditionFalse    = "profile_condition_not_matched"
	reasonProfileDefaultSuppressed = "default_profile_suppressed"
	reasonOwnerNotSelected         = "owner_module_not_selected"
	reasonModulePathNotSelected    = "module_path_not_selected_in_target"
	moduleCauseMessage             = "owner=%s profile=%s reason=%s target=(%s)"
	moduleSuppressorMessage        = " suppressed_by=%s"
)

// profileSelection is written by the native evaluator. Reporting never judges
// activation again, reads host state, or explores additional target hypotheses.
type profileSelection struct {
	reason, suppressor string
}

type moduleSelectionCause struct {
	declaration declaredModule
	condition   string
	selection   profileSelection
	ancestor    bool
}

func (plan *workspacePlan) selectionCauses(entry, name string) []moduleSelectionCause {
	trace := plan.selectionTraces[entry]
	var causes []moduleSelectionCause
	for _, condition := range trace.completed {
		if slices.Contains(trace.conditions[name], condition) {
			continue
		}
		causes = append(causes, plan.conditionCauses(name, condition, trace)...)
	}
	return causes
}

func (plan *workspacePlan) conditionCauses(name, condition string, trace moduleSelectionTrace) []moduleSelectionCause {
	queue, seen := []string{name}, map[string]bool{}
	var causes []moduleSelectionCause
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if seen[current] {
			continue
		}
		seen[current] = true
		for _, cause := range plan.exclusionCauses(current, condition, trace.covered, trace) {
			cause.ancestor = current != name
			causes = append(causes, cause)
			if cause.selection.reason == reasonOwnerNotSelected {
				queue = append(queue, cause.declaration.evidence.Location.Path)
			}
		}
	}
	return causes
}

func (plan *workspacePlan) exclusionCauses(name, condition string, covered map[string]bool, trace moduleSelectionTrace) []moduleSelectionCause {
	var causes []moduleSelectionCause
	for _, declaration := range plan.moduleEvidence[name] {
		owner := declaration.evidence.Location.Path
		if !covered[owner] {
			continue
		}
		selection := profileSelection{reason: reasonOwnerNotSelected}
		if slices.Contains(trace.conditions[owner], condition) {
			selection = trace.profiles[owner+"\x00"+condition][declaration.profile]
			if selection.reason == "" {
				selection.reason = reasonModulePathNotSelected
			}
		}
		causes = append(causes, moduleSelectionCause{declaration: declaration, condition: condition, selection: selection})
	}
	return causes
}

func exclusionReason(causes []moduleSelectionCause) string {
	reason := ""
	for _, cause := range causes {
		if cause.ancestor {
			continue
		}
		if reason != "" && reason != cause.selection.reason {
			return reasonNoScenario
		}
		reason = cause.selection.reason
	}
	if reason == "" {
		return reasonNoScenario
	}
	return reason
}

func selectionCauseDetails(causes []moduleSelectionCause, declarations []declaredModule) (string, []inventory.Reference) {
	var descriptions []string
	var evidence []inventory.Reference
	for _, declaration := range declarations {
		evidence = append(evidence, declaration.evidence)
	}
	for _, cause := range causes {
		ref := cause.declaration.evidence
		description := fmt.Sprintf(moduleCauseMessage, ref.Location.Path, cause.declaration.profile, cause.selection.reason, cause.condition)
		if cause.selection.suppressor != "" {
			description += fmt.Sprintf(moduleSuppressorMessage, cause.selection.suppressor)
		}
		if !slices.Contains(descriptions, description) {
			descriptions = append(descriptions, description)
		}
		if !slices.ContainsFunc(evidence, func(existing inventory.Reference) bool {
			return existing.Location.Path == ref.Location.Path && existing.NodeID == ref.NodeID && existing.InputSnapshot == ref.InputSnapshot
		}) {
			evidence = append(evidence, ref)
		}
	}
	slices.Sort(descriptions)
	return strings.Join(descriptions, "; "), evidence
}
