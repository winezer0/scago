package inventory

import (
	"encoding/json"
	"fmt"
	"sort"
)

const (
	ReasonNPMOptionalNotLocked      = "npm_optional_not_locked"
	npmEcosystem                    = "npm"
	NPMOverrideStatus               = "npm_override_status"
	NPMOverrideTarget               = "npm_override_target"
	NPMOverrideUnverified           = "unverified"
	NPMOverrideIgnored              = "ignored_non_root"
	DiagnosticNPMOverrideUnverified = "npm_override_unverified"
	DiagnosticNPMOverrideIgnored    = "npm_override_ignored_non_root"
	ReasonNPMOptionalPrecedence     = "npm_optional_precedence"
)

// NPMOverrideObservations retains rules, not resolver decisions. Effective stays
// empty: neither a lockfile nor an observed override proves that npm applied it.
// root must be false for workspace/dependency manifests. Locations are file-only;
// coordinates are unknown, rather than guessed from repeated JSON keys.
func NPMOverrideObservations(raw json.RawMessage, source string, root bool) ([]Decision, []Diagnostic) {
	var rules map[string]json.RawMessage
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return nil, nil
	}
	status, code := NPMOverrideUnverified, DiagnosticNPMOverrideUnverified
	if !root {
		status, code = NPMOverrideIgnored, DiagnosticNPMOverrideIgnored
	}
	if err := json.Unmarshal(raw, &rules); err != nil || rules == nil {
		return npmOverrideObservation(raw, source, "", status, code)
	}
	keys := make([]string, 0, len(rules))
	for key := range rules {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var decisions []Decision
	var diagnostics []Diagnostic
	for _, key := range keys {
		// Keep the selector with the original nested value. Replacements, $ refs,
		// ancestor selectors and unsupported shapes are all observations only.
		rule, err := json.Marshal(map[string]json.RawMessage{key: rules[key]})
		if err != nil {
			return npmOverrideObservation(raw, source, "", status, code)
		}
		d, issues := npmOverrideObservation(rule, source, key, status, code)
		decisions, diagnostics = append(decisions, d...), append(diagnostics, issues...)
	}
	return decisions, diagnostics
}

func npmOverrideObservation(raw json.RawMessage, source, target, status, code string) ([]Decision, []Diagnostic) {
	evidence := []Reference{{Kind: EvidenceManifest, Location: &Location{Path: source, LineBase: -1, ColumnBase: -1}}}
	decision := Decision{Kind: DecisionOverride, Original: string(raw), Native: append(json.RawMessage(nil), raw...), Context: map[string]string{NPMOverrideStatus: status, NPMOverrideTarget: target}, Evidence: evidence}
	message := fmt.Sprintf("npm overrides in %s: %s; rule retained without evaluating applicability or changing resolved versions: %s", source, status, raw)
	issue := Diagnostic{Code: code, Message: message, Ecosystem: npmEcosystem, Category: DiagnosticPolicy, CoverageImpact: CoverageNone, Severity: DiagnosticSeverityInfo, Evidence: evidence}
	return []Decision{decision}, []Diagnostic{issue}
}
