package mavenversion

import (
	"fmt"
	"strings"

	"github.com/winezer0/scago/inventory"
)

// DiagnosticJDKProfileEvaluation records included and excluded JDK conditions.
const DiagnosticJDKProfileEvaluation = "mvn_jdk_profile_evaluation"

// ProfileDecision records one hypothesis, rather than claiming a scan-host
// runtime. Callers only publish diagnostics from completed hypotheses.
func (s *Scenario) ProfileDecision(pom, profile, expression string, matched bool) inventory.Diagnostic {
	diagnostic := inventory.Diagnostic{Code: DiagnosticJDKProfileEvaluation, POM: pom, Profile: profile,
		Severity: inventory.DiagnosticSeverityInfo, Category: inventory.DiagnosticPolicy, CoverageImpact: inventory.CoverageNone,
		Message:  fmt.Sprintf("JDK predicate %q matched=%t under %s", expression, matched, strings.Join(s.Conditions(), " && ")),
		Evidence: []inventory.Reference{{Kind: inventory.EvidenceManifest, OriginalName: expression, Location: &inventory.Location{Path: pom, LineBase: -1, ColumnBase: -1}}}}
	if !supportedTargetPredicate(expression) {
		diagnostic.Code = inventory.DiagnosticProfileActivationUnknown
		diagnostic.Category = inventory.DiagnosticCoverage
		diagnostic.CoverageImpact = inventory.CoverageIncomplete
		diagnostic.UnknownConditions = []string{expression}
	}
	return diagnostic
}

func supportedTargetPredicate(expression string) bool {
	expression = strings.TrimLeft(strings.TrimSpace(expression), "!")
	if targetVersionPattern.MatchString(expression) {
		return true
	}
	if !strings.HasPrefix(expression, "[") && !strings.HasPrefix(expression, "(") {
		return false
	}
	if !supportedJDKRange(expression) {
		return false
	}
	_, err := parseJDKSet(expression)
	return err == nil
}
