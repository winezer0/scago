package sbom

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/winezer0/scago/inventory"
)

const (
	resultStatusProperty     = "scago:analysis-status"
	resultScopeProperty      = "scago:audit-scope"
	resultProjectionProperty = "scago:projection"
	resultReasonsProperty    = "scago:incomplete-reasons"
	resultFormatProperty     = "scago:full-result-format"
	projectionInventory      = "inventory"
	projectionConditional    = "conditional-candidates"
	producerAssertionCode    = "sbom_producer_assertion"
	producerAssertionMessage = "SBOM producer assertion %s=%s; this is not independently verified analysis coverage."
	openSCADiagnostic        = "opensca:diagnostic"
	openSCAError             = "opensca:error"
)

// MarshalCycloneDXResult exports standard dependency facts plus a small audit
// summary from a validated execution result. Properties are producer assertions;
// they cannot restore full conditions, decisions or execution evidence. Retain
// the Result JSON as the authoritative audit record. Document-only callers use
// MarshalCycloneDX, which makes no execution-status claim.
func MarshalCycloneDXResult(result inventory.Result) ([]byte, error) {
	result, err := result.Normalize()
	if err != nil {
		return nil, err
	}
	scope := inventory.Scope{}
	if result.Scope != nil {
		scope = *result.Scope
	}
	encodedScope, err := json.Marshal(scope)
	if err != nil {
		return nil, err
	}
	projection := projectionInventory
	if hasConditionalAlternatives(result.Document) {
		projection = projectionConditional
	}
	output := cycloneDXProjection(result.Document)
	output.Properties = []cycloneDXProperty{
		{Name: resultStatusProperty, Value: result.Status},
		{Name: resultScopeProperty, Value: string(encodedScope)},
		{Name: resultProjectionProperty, Value: projection},
		{Name: resultFormatProperty, Value: inventory.FormatResultJSON},
	}
	reasons := map[string]bool{}
	for _, diagnostic := range result.AllDiagnostics() {
		if diagnostic.Incomplete() && diagnostic.Code != "" {
			reasons[diagnostic.Code] = true
		}
	}
	codes := make([]string, 0, len(reasons))
	for code := range reasons {
		codes = append(codes, code)
	}
	if len(codes) > 0 {
		sort.Strings(codes)
		encoded, err := json.Marshal(codes)
		if err != nil {
			return nil, err
		}
		output.Properties = append(output.Properties, cycloneDXProperty{Name: resultReasonsProperty, Value: string(encoded)})
	}
	return json.Marshal(output)
}

func hasConditionalAlternatives(document inventory.Document) bool {
	scenarios := map[string]string{}
	for _, graph := range document.Graphs {
		if previous, exists := scenarios[graph.Entry]; exists && previous != graph.Scenario {
			return true
		}
		scenarios[graph.Entry] = graph.Scenario
	}
	return false
}

// Producer claims may add warnings, but never select components, alter versions,
// activate profiles or prove completeness. Unknown properties remain optional.
func attachProducerAssertions(document *Document, properties []cycloneDXProperty) {
	for _, property := range properties {
		if !auditProperty(property.Name) {
			continue
		}
		impact := inventory.CoverageNone
		if property.Name == resultStatusProperty && (property.Value == inventory.StatusPartial || property.Value == inventory.StatusFailed) || property.Name == openSCADiagnostic || property.Name == openSCAError {
			impact = inventory.CoverageIncomplete
		}
		document.Diagnostics = append(document.Diagnostics, inventory.Diagnostic{
			Code: producerAssertionCode, Category: inventory.DiagnosticPolicy, CoverageImpact: impact,
			Message: fmt.Sprintf(producerAssertionMessage, property.Name, property.Value),
			Context: map[string]string{property.Name: property.Value},
		})
	}
}

func auditProperty(name string) bool {
	switch name {
	case resultStatusProperty, resultScopeProperty, resultProjectionProperty, resultReasonsProperty, resultFormatProperty, openSCADiagnostic, openSCAError:
		return true
	default:
		return false
	}
}
