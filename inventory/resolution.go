package inventory

import "sort"

// DeclarationResolution identifies an explicitly reported effective dependency.
// Unlinked native decisions never override another analyzer's declaration.
type DeclarationResolution struct {
	Version     string
	DecisionIDs []string
	Excluded    bool
	Conflict    bool
}

// DeclarationResolutions indexes decisions by explicit declaration and occurrence
// references. Package names and version strings alone never establish identity.
func DeclarationResolutions(document Document) map[string]DeclarationResolution {
	declarations := make(map[string]Declaration)
	for _, component := range document.Components {
		for _, declaration := range component.Declarations {
			declarations[declaration.ID] = declaration
		}
	}
	result := make(map[string]DeclarationResolution)
	for _, decision := range document.Decisions {
		if decision.Kind != DecisionMediation && decision.Kind != DecisionOverride && decision.Kind != DecisionReplacement && decision.Kind != DecisionExclusion {
			continue
		}
		for _, id := range decision.DeclarationIDs {
			declaration, exists := declarations[id]
			if !exists {
				continue
			}
			value := result[id]
			excluded := decision.Kind == DecisionExclusion
			invalid := decision.NodeID == "" || decision.NodeID != declaration.NodeID || decision.Original != declaration.Version || (!excluded && decision.Effective == "")
			if len(value.DecisionIDs) > 0 && (value.Version != decision.Effective || value.Excluded != excluded) {
				invalid = true
			}
			value.Conflict = value.Conflict || invalid
			value.Version, value.Excluded = decision.Effective, excluded
			value.DecisionIDs = append(value.DecisionIDs, decision.ID)
			result[id] = value
		}
	}
	for id, value := range result {
		sort.Strings(value.DecisionIDs)
		result[id] = value
	}
	return result
}
