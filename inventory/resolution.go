package inventory

import (
	"fmt"
	"sort"

	packageurl "github.com/package-url/packageurl-go"
)

const (
	invalidDecisionValueKindMessage = "unknown decision value kind %q"
	invalidDecisionPackageMessage   = "package decision requires valid package URLs"
)

// DeclarationResolution identifies an explicitly reported effective dependency.
// PURL, ComponentID and NodeID come from the linked effective occurrence; they are
// never inferred from names. Conflicting evidence clears the effective identity
// and version. DecisionIDs remain available for inspecting the original facts.
type DeclarationResolution struct {
	Version     string
	PURL        string
	ComponentID string
	NodeID      string
	DecisionIDs []string
	Excluded    bool
	Conflict    bool
}

// DeclarationResolutions indexes decisions by explicit declaration and occurrence
// references. Version decisions must agree; package steps must form one complete
// path from Declaration.SubjectPURL to the linked component, independently of
// document order. Unlinked observations never override another declaration.
// Sparse legacy version-only inventories may omit the effective node; in that
// case the version remains queryable but no component identity is asserted.
func DeclarationResolutions(document Document) map[string]DeclarationResolution {
	declarations := make(map[string]declarationRecord)
	ambiguous := make(map[string]bool)
	for _, record := range declarationsIn(document) {
		if _, exists := declarations[record.value.ID]; exists {
			ambiguous[record.value.ID] = true
		}
		declarations[record.value.ID] = record
	}
	linked := make(map[string][]Decision)
	for _, decision := range document.Decisions {
		if !resolutionDecision(decision.Kind) {
			continue
		}
		for _, id := range decision.DeclarationIDs {
			linked[id] = append(linked[id], decision)
		}
	}
	facts := newResolutionFacts(document)
	result := make(map[string]DeclarationResolution)
	for id, decisions := range linked {
		if declaration, exists := declarations[id]; exists {
			result[id] = facts.resolve(declaration, decisions, ambiguous[id])
		}
	}
	return result
}

func resolutionDecision(kind string) bool {
	return kind == DecisionMediation || kind == DecisionOverride || kind == DecisionReplacement || kind == DecisionExclusion
}

func decisionValueKind(decision Decision) string {
	if decision.ValueKind == "" {
		return DecisionValueVersion
	}
	return decision.ValueKind
}

func validateDecisionValues(decision Decision) error {
	switch decisionValueKind(decision) {
	case DecisionValueVersion:
		return nil
	case DecisionValuePackage:
		_, originalErr := packageurl.FromString(decision.Original)
		_, effectiveErr := packageurl.FromString(decision.Effective)
		if originalErr != nil || effectiveErr != nil && (decision.Kind != DecisionExclusion || decision.Effective != "") {
			return fmt.Errorf(invalidDecisionPackageMessage)
		}
		return nil
	default:
		return fmt.Errorf(invalidDecisionValueKindMessage, decision.ValueKind)
	}
}

type resolutionEvidence struct {
	version                                  string
	hasVersion, included, excluded, conflict bool
	packages                                 []Decision
	ids                                      []string
}

func (e *resolutionEvidence) accept(decision Decision, declaration Declaration) {
	e.ids = append(e.ids, decision.ID)
	if decision.NodeID == "" || decision.NodeID != declaration.NodeID || validateDecisionValues(decision) != nil {
		e.conflict = true
	}
	if decision.Kind == DecisionExclusion {
		e.excluded = true
		original, reported := declaration.Version, decision.Original
		if decisionValueKind(decision) == DecisionValuePackage {
			original = CanonicalPURL(declaration.SubjectPURL)
			reported = CanonicalPURL(reported)
		}
		e.conflict = e.conflict || reported != original || decision.Effective != ""
		return
	}
	e.included = true
	if decisionValueKind(decision) == DecisionValuePackage {
		e.packages = append(e.packages, decision)
		return
	}
	e.conflict = e.conflict || decision.Original != declaration.Version || decision.Effective == "" || e.hasVersion && e.version != decision.Effective
	e.version, e.hasVersion = decision.Effective, true
}

type resolutionFacts struct {
	nodes               map[string]Node
	components          map[string]Component
	ambiguousNodes      map[string]bool
	ambiguousComponents map[string]bool
}

func newResolutionFacts(document Document) resolutionFacts {
	facts := resolutionFacts{map[string]Node{}, map[string]Component{}, map[string]bool{}, map[string]bool{}}
	for _, node := range document.Nodes {
		if _, exists := facts.nodes[node.ID]; exists {
			facts.ambiguousNodes[node.ID] = true
		}
		facts.nodes[node.ID] = node
	}
	for _, values := range [][]Component{document.Components, document.ProjectComponents} {
		for _, component := range values {
			if _, exists := facts.components[component.ID]; exists {
				facts.ambiguousComponents[component.ID] = true
			}
			facts.components[component.ID] = component
		}
	}
	return facts
}

func (facts resolutionFacts) resolve(record declarationRecord, decisions []Decision, ambiguous bool) DeclarationResolution {
	evidence := resolutionEvidence{conflict: ambiguous}
	for _, decision := range decisions {
		evidence.accept(decision, record.value)
	}
	sort.Strings(evidence.ids)
	value := DeclarationResolution{Version: evidence.version, DecisionIDs: evidence.ids, Excluded: evidence.excluded,
		Conflict: evidence.conflict || evidence.included && evidence.excluded}
	if evidence.excluded {
		return clearConflictedResolution(value)
	}
	// A standalone declaration's node identifies its owner, not an effective
	// dependency. Its explicit version decision cannot turn that owner into the
	// dependency identity; a package path requires an attached declaration.
	if record.component == "" {
		value.Conflict = value.Conflict || len(evidence.packages) > 0
		return clearConflictedResolution(value)
	}
	node, nodeExists := facts.nodes[record.value.NodeID]
	component, componentExists := facts.components[node.ComponentID]
	value.Conflict = value.Conflict || facts.ambiguousNodes[node.ID] || facts.ambiguousComponents[component.ID] || nodeExists && !componentExists
	if record.component != "" && nodeExists && node.ComponentID != record.component {
		value.Conflict = true
	}
	if nodeExists && componentExists {
		value.NodeID, value.ComponentID, value.PURL = node.ID, component.ID, CanonicalPURL(component.PURL)
		value = resolveComponentVersion(value, component, evidence.hasVersion)
	}
	if len(evidence.packages) > 0 {
		value.Conflict = value.Conflict || !nodeExists || !componentExists || !validPackagePath(record.value.SubjectPURL, value.PURL, evidence.packages)
	}
	return clearConflictedResolution(value)
}

func resolveComponentVersion(value DeclarationResolution, component Component, hasVersion bool) DeclarationResolution {
	version := component.Version
	if parsed, err := packageurl.FromString(component.PURL); err == nil {
		value.Conflict = value.Conflict || version != "" && parsed.Version != "" && version != parsed.Version
		if version == "" {
			version = parsed.Version
		}
	}
	value.Conflict = value.Conflict || hasVersion && version != "" && value.Version != version
	if !hasVersion {
		value.Version = version
	}
	return value
}

// validPackagePath checks an unordered, nonbranching chain. Intermediate package
// versions are evidence, not competing final versions. Every step must be used;
// disconnected paths, cycles and conflicting destinations cannot prove a result.
func validPackagePath(original, effective string, decisions []Decision) bool {
	if _, err := packageurl.FromString(original); err != nil {
		return false
	}
	steps := map[string]string{}
	for _, decision := range decisions {
		from, to := CanonicalPURL(decision.Original), CanonicalPURL(decision.Effective)
		if previous, exists := steps[from]; exists && previous != to {
			return false
		}
		steps[from] = to
	}
	current, end := CanonicalPURL(original), CanonicalPURL(effective)
	visited := map[string]bool{}
	for next, exists := steps[current]; exists; next, exists = steps[current] {
		if visited[current] {
			return false
		}
		visited[current] = true
		current = next
	}
	return current == end && len(visited) == len(steps)
}

func clearConflictedResolution(value DeclarationResolution) DeclarationResolution {
	if value.Conflict || value.Excluded {
		value.Version, value.PURL, value.ComponentID, value.NodeID = "", "", "", ""
	}
	return value
}
