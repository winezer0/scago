package inventory

import "sort"

// normalizeRelations combines repeated observations of the same occurrence edge.
// Conflicting explicit IDs survive for validation; package equality is irrelevant.
func normalizeRelations(values []Relation) []Relation {
	var output []Relation
	seen := map[string]int{}
	for _, relation := range values {
		key := identity(relationPrefix, relation.ID, relation.From, relation.To, relation.Relationship)
		if index, ok := seen[key]; ok {
			output[index].DeclarationIDs = distinctEvidence(output[index].DeclarationIDs, relation.DeclarationIDs)
			output[index].Evidence = distinctEvidence(output[index].Evidence, relation.Evidence)
			continue
		}
		seen[key] = len(output)
		output = append(output, relation)
	}
	return output
}

// RelationshipDependsOn identifies a directed dependency edge.
const RelationshipDependsOn = "depends_on"

// NormalizeEdges returns unique dependency evidence in deterministic order.
// It preserves project and unresolved references rather than guessing ownership.
func NormalizeEdges(edges []Edge) []Edge {
	seen := make(map[Edge]struct{}, len(edges))
	result := make([]Edge, 0, len(edges))
	for _, edge := range edges {
		if _, exists := seen[edge]; exists {
			continue
		}
		seen[edge] = struct{}{}
		result = append(result, edge)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].From != result[j].From {
			return result[i].From < result[j].From
		}
		if result[i].To != result[j].To {
			return result[i].To < result[j].To
		}
		return result[i].Relationship < result[j].Relationship
	})
	return result
}
