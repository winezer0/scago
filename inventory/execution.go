package inventory

import "fmt"

const (
	DiagnosticCoverageUnknown = "analysis_coverage_unknown"
	DiagnosticExecutionFailed = "analysis_execution_failed"
	coverageUnknownMessage    = "The producer did not report analysis coverage; retained facts do not establish complete resolution."
	invalidProducerStatus     = "%w: unknown producer status %q"
)

// Execution describes the producer's coverage claim and execution outcome.
// An empty Status means unknown coverage, including successful legacy engines.
// Error describes execution or mapping failure; it is retained as a diagnostic.
// Neither missing Maven context nor an absent discovery manifest is fabricated.
type Execution struct {
	Status      string
	Error       error
	Diagnostics []Diagnostic
}

// NewResult publishes native or imported facts through the shared contract.
// It owns the resulting collections. Execution failures produce partial results
// when facts exist and failed results otherwise. The returned error describes
// an invalid contract, rather than the already recorded producer failure.
func NewResult(document Document, execution Execution) (Result, error) {
	switch execution.Status {
	case "", StatusComplete, StatusPartial, StatusFailed:
	default:
		return Result{}, fmt.Errorf(invalidProducerStatus, ErrInvalidResult, execution.Status)
	}
	result := Result{Document: document, Status: execution.Status, Diagnostics: append([]Diagnostic(nil), execution.Diagnostics...)}
	if execution.Error != nil {
		result.Status = StatusFailed
		if result.hasFacts() {
			result.Status = StatusPartial
		}
		result.Diagnostics = append(result.Diagnostics, Diagnostic{Code: DiagnosticExecutionFailed, Message: execution.Error.Error(),
			Category: DiagnosticExecution, CoverageImpact: CoverageIncomplete})
	}
	return result.Normalize()
}
