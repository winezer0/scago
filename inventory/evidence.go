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
			d.ID = identity(declarationPrefix, d.NodeID, d.SubjectPURL, d.OwnerPURL, d.Context, d.Disposition, d.Reason, d.Version, d.Scope, d.DeclaredScope, d.EffectiveScope, d.Optional, d.Conditions, d.Exclusions, d.Evidence)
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
	// Development is true only when every contributing occurrence proves it.
	if !DevelopmentOnly(*target) || !DevelopmentOnly(incoming) {
		if target.Scope == ScopeDevelopment {
			target.Scope = ""
		}
	} else {
		target.Scope = ScopeDevelopment
	}
	target.Evidence = distinctEvidence(target.Evidence, incoming.Evidence)
	target.Declarations = distinctEvidence(target.Declarations, incoming.Declarations)
	target.ToolDeclarations = distinctEvidence(target.ToolDeclarations, incoming.ToolDeclarations)
	target.SourceEngines = distinctEvidence(target.SourceEngines, incoming.SourceEngines)
	if len(target.Declarations) > 0 {
		target.DeclaredVersion = commonDeclaredVersion(target.Declarations)
	}
}

// A package summary must describe retained declarations, never resurrect syntax
// whose owning occurrence or parent path has been removed by a projection.
func commonDeclaredVersion(declarations []Declaration) string {
	if len(declarations) == 0 {
		return ""
	}
	version := declarations[0].Version
	for _, declaration := range declarations[1:] {
		if declaration.Version != version {
			return ""
		}
	}
	return version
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

// VersionSourceDeclaredExact identifies exact declaration syntax without
// asserting that the version was selected or that the artifact exists.
const VersionSourceDeclaredExact = "declared_exact"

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
		case VersionSourceDeclaredExact:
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
