package inventory

import (
	"maps"
	"slices"
	"sort"
)

const (
	DiagnosticPolicy                      = "policy"
	DiagnosticCoverage                    = "coverage"
	DiagnosticExecution                   = "execution"
	CoverageNone                          = "none"
	CoverageIncomplete                    = "incomplete"
	DiagnosticBuildDisabled               = "build_disabled"
	DiagnosticProfileActivationUnknown    = "mvn_profile_activation_unknown"
	DiagnosticProfileExplorationLimited   = "mvn_profile_exploration_limited"
	DiagnosticLegacy                      = "legacy_diagnostic"
	DiagnosticDependencyVersionUnresolved = "dependency_version_unresolved"
	DiagnosticSeverityInfo                = "info"
	DiagnosticSeverityWarning             = "warning"
)

// Incomplete reports whether a diagnostic prevents a complete coverage claim.
// Legacy diagnostics without explicit impact remain conservative.
func (d Diagnostic) Incomplete() bool {
	return d.CoverageImpact != CoverageNone
}

// IncompleteForScope evaluates coverage against an explicit audit policy.
func (d Diagnostic) IncompleteForScope(excludeDevelopment bool) bool {
	return d.Incomplete() && (d.Category == DiagnosticExecution || !(excludeDevelopment && d.DevelopmentOnly()))
}

// DevelopmentOnly requires complete attribution and explicit development scope
// on every affected instance. Missing owners remain incomplete coverage.
func (d Diagnostic) DevelopmentOnly() bool {
	if !d.AttributionComplete || len(d.Occurrences) == 0 {
		return false
	}
	for _, occurrence := range d.Occurrences {
		if occurrence.Scope != ScopeDevelopment {
			return false
		}
	}
	return true
}

// AggregateDiagnostics groups the same problem while retaining independent
// affected instances and evidence. Unknown attribution survives aggregation.
func AggregateDiagnostics(input []Diagnostic) []Diagnostic {
	groups := make(map[string]Diagnostic)
	for _, diagnostic := range input {
		if diagnostic.Severity == "" {
			diagnostic.Severity = DiagnosticSeverityWarning
			if diagnostic.CoverageImpact == CoverageNone {
				diagnostic.Severity = DiagnosticSeverityInfo
			}
		}
		keyRecord := diagnostic
		keyRecord.Context = maps.Clone(diagnostic.Context)
		keyRecord.Occurrences, keyRecord.Evidence = nil, nil
		keyRecord.OccurrenceCount = 0
		keyRecord.AttributionComplete = false
		keyRecord.UnknownConditions = slices.Clone(diagnostic.UnknownConditions)
		sort.Strings(keyRecord.UnknownConditions)
		key := identity(diagnosticPrefix, keyRecord)
		prior, exists := groups[key]
		if !exists {
			prior = keyRecord
			prior.Occurrences = nil
			prior.Evidence = nil
			prior.OccurrenceCount = 0
		}
		prior.Occurrences = append(prior.Occurrences, diagnostic.Occurrences...)
		prior.Evidence = append(prior.Evidence, diagnostic.Evidence...)
		count := diagnostic.OccurrenceCount
		if count < 1 {
			count = 1
		}
		prior.OccurrenceCount += count
		prior.AttributionComplete = diagnostic.AttributionComplete && (!exists || prior.AttributionComplete)
		groups[key] = prior
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]Diagnostic, 0, len(keys))
	for _, key := range keys {
		diagnostic := groups[key]
		diagnostic.Occurrences = uniqueDiagnosticOccurrences(diagnostic.Occurrences)
		diagnostic.Evidence = stableDiagnosticValues(diagnostic.Evidence)
		result = append(result, diagnostic)
	}
	return result
}

func uniqueDiagnosticOccurrences(input []DiagnosticOccurrence) []DiagnosticOccurrence {
	input = slices.Clone(input)
	for i := range input {
		input[i].Evidence = stableDiagnosticValues(input[i].Evidence)
	}
	return stableDiagnosticValues(input)
}

func stableDiagnosticValues[T any](input []T) []T {
	if len(input) == 0 {
		return nil
	}
	items := make(map[string]T)
	for _, occurrence := range input {
		items[identity(diagnosticPrefix, occurrence)] = occurrence
	}
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]T, 0, len(keys))
	for _, key := range keys {
		result = append(result, items[key])
	}
	return result
}

// NormalizeDiagnostics removes only identical records. Different owners, evidence,
// conditions or impacts remain independent. The returned slices belong to the caller.
func NormalizeDiagnostics(input []Diagnostic) []Diagnostic {
	var result []Diagnostic
	seen := make(map[string]bool, len(input))
	for _, diagnostic := range input {
		key := identity(diagnosticPrefix, diagnostic)
		if seen[key] {
			continue
		}
		seen[key] = true
		diagnostic.UnknownConditions = slices.Clone(diagnostic.UnknownConditions)
		diagnostic.Context = maps.Clone(diagnostic.Context)
		diagnostic.Evidence = ownReferences(diagnostic.Evidence)
		diagnostic.Occurrences = slices.Clone(diagnostic.Occurrences)
		for i := range diagnostic.Occurrences {
			diagnostic.Occurrences[i].Evidence = ownReferences(diagnostic.Occurrences[i].Evidence)
		}
		result = append(result, diagnostic)
	}
	return result
}
