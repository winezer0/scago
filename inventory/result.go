package inventory

import (
	"encoding/json"
	"errors"
	"fmt"
)

// FormatResultJSON identifies the execution envelope, distinct from a Document.
const FormatResultJSON = "scago-json"

// ErrInvalidResult identifies inconsistent execution envelopes or graph contracts.
var ErrInvalidResult = errors.New("invalid inventory result")

// AllDiagnostics returns independent task and document diagnostics, removing only
// identical records. Aggregated occurrence counts are not added a second time.
func (result Result) AllDiagnostics() []Diagnostic {
	return NormalizeDiagnostics(append(append([]Diagnostic(nil), result.Document.Diagnostics...), result.Diagnostics...))
}

func incompleteDiagnostics(diagnostics []Diagnostic) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Incomplete() {
			return true
		}
	}
	return false
}

// Normalize prepares a publishable result without rebinding a different origin.
// Missing envelope values are filled; conflicting origins or schemas fail.
// An absent status retains unknown coverage as partial with a diagnostic.
// Incomplete diagnostics downgrade complete to partial, never erase known facts.
// An explicitly partial/failed result is never silently promoted.
func (result Result) Normalize() (Result, error) {
	if result.Scope != nil {
		scope := *result.Scope
		result.Scope = &scope
	}
	for _, schema := range []string{result.SchemaVersion, result.Document.SchemaVersion} {
		if schema != "" && schema != SchemaVersion {
			return Result{}, fmt.Errorf("%w: %q", ErrSchema, schema)
		}
	}
	if result.Origin == (Origin{}) {
		result.Origin = result.Document.Origin
	}
	if result.Document.Origin == (Origin{}) {
		result.Document.Origin = result.Origin
	}
	if result.Origin != result.Document.Origin {
		return Result{}, fmt.Errorf("%w: execution and document origins differ", ErrInvalidResult)
	}
	result.SchemaVersion = SchemaVersion
	result.Document = Normalize(result.Document)
	if result.Status == "" {
		result.Status = StatusPartial
		result.Diagnostics = append(append([]Diagnostic(nil), result.Diagnostics...), Diagnostic{Code: DiagnosticCoverageUnknown, Message: coverageUnknownMessage,
			Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete})
	}
	seen := map[string]bool{}
	for _, diagnostic := range result.Document.Diagnostics {
		seen[identity(diagnosticPrefix, diagnostic)] = true
	}
	var task []Diagnostic
	for _, diagnostic := range NormalizeDiagnostics(result.Diagnostics) {
		if !seen[identity(diagnosticPrefix, diagnostic)] {
			task = append(task, diagnostic)
		}
	}
	result.Diagnostics = task
	if result.Status == StatusComplete && (incompleteDiagnostics(result.AllDiagnostics()) || result.Document.Analysis.incomplete(result.Scope)) {
		result.Status = StatusPartial
	}
	if err := result.Validate(); err != nil {
		return Result{}, err
	}
	return result, nil
}

// Validate verifies the published envelope and all diagnostic/graph ownership.
// Complete means no reported coverage gaps within the caller's analysis scope;
// callers must report unsupported stages and unexplored inputs as diagnostics.
func (result Result) Validate() error {
	if err := result.Document.Analysis.validate(); err != nil {
		return err
	}
	if result.SchemaVersion != SchemaVersion || result.Document.SchemaVersion != SchemaVersion {
		return fmt.Errorf("%w: result and document must use schema %s", ErrSchema, SchemaVersion)
	}
	if result.Origin != result.Document.Origin {
		return fmt.Errorf("%w: execution and document origins differ", ErrInvalidResult)
	}
	switch result.Status {
	case StatusComplete:
		if incompleteDiagnostics(result.AllDiagnostics()) || result.Document.Analysis.incomplete(result.Scope) {
			return fmt.Errorf("%w: complete result has incomplete coverage", ErrInvalidResult)
		}
	case StatusPartial:
	case StatusFailed:
		if result.hasFacts() {
			return fmt.Errorf("%w: failed results cannot publish dependency facts; use partial", ErrInvalidResult)
		}
	default:
		return fmt.Errorf("%w: unknown status %q", ErrInvalidResult, result.Status)
	}
	document := result.Document
	document.Diagnostics = result.AllDiagnostics()
	if err := validateDocument(document); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidResult, err)
	}
	return nil
}

func (result Result) hasFacts() bool {
	d := result.Document
	return len(d.Components)+len(d.ProjectComponents)+len(d.Nodes)+len(d.Relations)+len(d.Edges)+len(d.Declarations)+len(d.Decisions) > 0
}

// MarshalJSON publishes the same normalized contract used by analyzers.
func (result Result) MarshalJSON() ([]byte, error) {
	normalized, err := result.Normalize()
	if err != nil {
		return nil, err
	}
	type wire Result
	return json.Marshal(wire(normalized))
}

// UnmarshalJSON rejects inconsistent stored statuses, schemas and graph links.
// It assigns the receiver only after validation succeeds.
func (result *Result) UnmarshalJSON(data []byte) error {
	type wire Result
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	value := Result(decoded)
	if err := value.Validate(); err != nil {
		return err
	}
	normalized, err := value.Normalize()
	if err != nil {
		return err
	}
	*result = normalized
	return nil
}
