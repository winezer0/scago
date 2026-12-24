package inventory

import (
	packageurl "github.com/package-url/packageurl-go"
	"strings"
)

const (
	IdentityIncomplete           = "incomplete"
	DiagnosticIdentityIncomplete = "component_identity_incomplete"
	identityIncompleteMessage    = "component identity contains unresolved Maven properties"
)

// IdentityComplete excludes unresolved expressions from concrete package queries.
// The original PURL remains an internal expression for identity and graph evidence.
func IdentityComplete(component Component) bool {
	if component.IdentityStatus == IdentityIncomplete {
		return false
	}
	parsed, err := packageurl.FromString(component.PURL)
	if err != nil {
		return false
	}
	if strings.Contains(parsed.Namespace+parsed.Name+parsed.Version, "${") {
		return false
	}
	for _, qualifier := range parsed.Qualifiers {
		if strings.Contains(qualifier.Value, "${") {
			return false
		}
	}
	return true
}

func diagnoseIdentities(document Document) Document {
	seen := map[string]bool{}
	for _, d := range document.Diagnostics {
		if d.Code == DiagnosticIdentityIncomplete {
			seen[d.ComponentRef] = true
		}
	}
	for i := range document.Components {
		component := &document.Components[i]
		if component.PURL == "" || IdentityComplete(*component) {
			continue
		}
		parsed, err := packageurl.FromString(component.PURL)
		if err != nil || parsed.Type != packageurl.TypeMaven {
			continue
		}
		component.IdentityStatus = IdentityIncomplete
		if seen[component.ID] {
			continue
		}
		seen[component.ID] = true
		document.Diagnostics = append(document.Diagnostics, Diagnostic{
			Code: DiagnosticIdentityIncomplete, Message: identityIncompleteMessage,
			Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete,
			ComponentRef: component.ID, Evidence: component.Evidence,
		})
	}
	document.Diagnostics = NormalizeDiagnostics(document.Diagnostics)
	return document
}
