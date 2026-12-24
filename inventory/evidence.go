package inventory

import (
	"encoding/json"
	"sort"
)

// NormalizeStandaloneDeclarations preserves non-effective evidence independently
// of effective component statistics, matching, and standard dependency edges.
func NormalizeStandaloneDeclarations(values []Declaration) []Declaration {
	values = distinctEvidence[Declaration](nil, values)
	for i := range values {
		d := &values[i]
		if d.ID == "" {
			d.ID = identity(declarationPrefix, d.SubjectPURL, d.OwnerPURL, d.Context, d.Disposition, d.Reason, d.Version, d.Scope, d.DeclaredScope, d.EffectiveScope, d.Optional, d.Conditions, d.Exclusions, d.Evidence)
		}
	}
	sort.Slice(values, func(i, j int) bool { return values[i].ID < values[j].ID })
	return values
}

// MergeComponentEvidence combines records of the same component identity without
// discarding occurrence declarations. It owns the resulting slices.
func MergeComponentEvidence(target *Component, incoming Component) {
	MergeVersionEvidence(target, incoming)
	target.Direct = target.Direct || incoming.Direct
	if target.Scope == "" {
		target.Scope = incoming.Scope
	}
	target.Evidence = distinctEvidence(target.Evidence, incoming.Evidence)
	target.Declarations = distinctEvidence(target.Declarations, incoming.Declarations)
	target.ToolDeclarations = distinctEvidence(target.ToolDeclarations, incoming.ToolDeclarations)
	target.SourceEngines = distinctEvidence(target.SourceEngines, incoming.SourceEngines)
}

func distinctEvidence[T any](left, right []T) []T {
	if len(left)+len(right) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(left)+len(right))
	result := make([]T, 0, len(left)+len(right))
	for _, values := range [][]T{left, right} {
		for _, value := range values {
			encoded, _ := json.Marshal(value) // Contract evidence contains JSON primitives only.
			key := string(encoded)
			if !seen[key] {
				seen[key] = true
				result = append(result, value)
			}
		}
	}
	return result
}

// VersionSourceResolved identifies a selected native dependency graph version,
// independently of the engine that produced it.
const VersionSourceResolved = "resolved"

// MergeVersionEvidence retains declared syntax and the strongest version evidence.
// Callers merge only components with the same canonical PURL.
func MergeVersionEvidence(target *Component, incoming Component) {
	if target.DeclaredVersion == "" {
		target.DeclaredVersion = incoming.DeclaredVersion
	}
	rank := func(source string) int {
		switch source {
		case "actual":
			return 5
		case VersionSourceResolved:
			return 4
		case "declared_exact":
			return 3
		case "published_endpoint":
			return 2
		case "boundary_fallback":
			return 1
		default:
			return 0
		}
	}
	if rank(incoming.VersionSource) > rank(target.VersionSource) {
		target.VersionSource = incoming.VersionSource
	}
}
