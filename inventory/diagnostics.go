package inventory

import (
	"slices"
)

const (
	DiagnosticPolicy                   = "policy"
	DiagnosticCoverage                 = "coverage"
	DiagnosticExecution                = "execution"
	CoverageNone                       = "none"
	CoverageIncomplete                 = "incomplete"
	DiagnosticBuildDisabled            = "build_disabled"
	DiagnosticProfileActivationUnknown = "mvn_profile_activation_unknown"
	DiagnosticLegacy                   = "legacy_diagnostic"
)

// Incomplete reports whether a diagnostic prevents a complete coverage claim.
// Legacy diagnostics without explicit impact remain conservative.
func (d Diagnostic) Incomplete() bool {
	return d.CoverageImpact != CoverageNone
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
		diagnostic.Evidence = slices.Clone(diagnostic.Evidence)
		result = append(result, diagnostic)
	}
	return result
}
