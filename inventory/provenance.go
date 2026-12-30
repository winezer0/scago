package inventory

import (
	"encoding/json"
	"maps"
	"slices"
)

const (
	SchemaVersion        = "1.6"
	FormatJSON           = "scago-inventory-json"
	OriginAnalyzer       = "analyzer"
	OriginImport         = "import"
	StatusComplete       = "complete"
	StatusPartial        = "partial"
	StatusFailed         = "failed"
	DecisionMediation    = "mediation"
	DecisionReplacement  = "replacement"
	DecisionOverride     = "override"
	DecisionExclusion    = "exclusion"
	DecisionValueVersion = "version"
	DecisionValuePackage = "package"
	EvidenceManifest     = "manifest"
	// EvidenceModuleEntry identifies graph ownership, not a textual declaration.
	EvidenceModuleEntry = "module_entry"
	// EvidenceLockfile identifies a record or dependency requirement in a lockfile.
	EvidenceLockfile         = "lockfile"
	EvidenceConfiguration    = "configuration"
	EvidenceSourceImport     = "source_import"
	EvidenceInstallCommand   = "install_command"
	VersionNotDeclared       = "not_declared"
	VersionNotResolved       = "not_resolved"
	DeclarationNotPropagated = "not_propagated"
	ReasonExternalOptional   = "external_optional"
	ContextModule            = "module"
)

// Origin records execution provenance, independently of tools declared in an input SBOM.
type Origin struct {
	InputSnapshot     string `json:"input_snapshot,omitempty"`
	Kind              string `json:"kind"`
	AnalyzerID        string `json:"analyzer_id,omitempty"`
	AnalyzerVersion   string `json:"analyzer_version,omitempty"`
	RunID             string `json:"run_id,omitempty"`
	InputFingerprint  string `json:"input_fingerprint,omitempty"`
	ConfigFingerprint string `json:"config_fingerprint,omitempty"`
}

// Reference points to an original record in an independently retained analyzer graph.
type Reference struct {
	Kind          string    `json:"kind,omitempty"`
	OriginalName  string    `json:"original_name,omitempty"`
	VersionReason string    `json:"version_reason,omitempty"`
	AnalyzerID    string    `json:"analyzer_id"`
	RunID         string    `json:"run_id,omitempty"`
	NodeID        string    `json:"node_id,omitempty"`
	EdgeID        string    `json:"edge_id,omitempty"`
	InputSnapshot string    `json:"input_snapshot,omitempty"`
	Location      *Location `json:"location,omitempty"`
}

// Location uses explicit coordinate conventions; a nil coordinate means unknown.
// EndExclusive describes the end of a half-open interval when an end is available.
type Location struct {
	Path         string `json:"path"`
	Snapshot     string `json:"snapshot,omitempty"`
	Line         *int   `json:"line,omitempty"`
	Column       *int   `json:"column,omitempty"`
	EndLine      *int   `json:"end_line,omitempty"`
	EndColumn    *int   `json:"end_column,omitempty"`
	LineBase     int    `json:"line_base"`
	ColumnBase   int    `json:"column_base"`
	ColumnUnit   string `json:"column_unit,omitempty"`
	EndExclusive bool   `json:"end_exclusive"`
}

// Tool is a producer assertion from an imported document, not execution provenance.
type Tool struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// Node is an occurrence of a component in a module, framework or platform context.
type Node struct {
	// Purpose describes this occurrence, independently of its package identity.
	Purpose       string            `json:"purpose,omitempty"`
	GraphID       string            `json:"graph_id"`
	Directness    string            `json:"directness"`
	DiagnosticRef string            `json:"diagnostic_ref,omitempty"`
	ID            string            `json:"id"`
	ComponentID   string            `json:"component_id"`
	OriginalRef   string            `json:"original_ref,omitempty"`
	Context       map[string]string `json:"context,omitempty"`
	Evidence      []Reference       `json:"evidence,omitempty"`
	Project       bool              `json:"project,omitempty"`
}

// Relation preserves occurrence endpoints; package-level edges are only a projection.
type Relation struct {
	ID             string      `json:"id"`
	From           string      `json:"from"`
	To             string      `json:"to"`
	Relationship   string      `json:"relationship"`
	DeclarationIDs []string    `json:"declaration_ids,omitempty"`
	Evidence       []Reference `json:"evidence,omitempty"`
}

// Declaration preserves per-path semantics. Optional nil means not reported.
// SubjectPURL on an attached declaration anchors its reported package decision
// path; Version independently preserves the original declaration expression.
type Declaration struct {
	// Standalone declarations describe observed syntax without creating an effective node.
	SubjectPURL    string            `json:"subject_purl,omitempty"`
	OwnerPURL      string            `json:"owner_purl,omitempty"`
	Context        map[string]string `json:"context,omitempty"`
	Disposition    string            `json:"disposition,omitempty"`
	Reason         string            `json:"reason,omitempty"`
	DeclaredScope  string            `json:"declared_scope,omitempty"`
	EffectiveScope string            `json:"effective_scope,omitempty"`
	ID             string            `json:"id"`
	NodeID         string            `json:"node_id,omitempty"`
	Version        string            `json:"version,omitempty"`
	Scope          string            `json:"scope,omitempty"`
	Optional       *bool             `json:"optional,omitempty"`
	Conditions     []string          `json:"conditions,omitempty"`
	Exclusions     []string          `json:"exclusions,omitempty"`
	Evidence       []Reference       `json:"evidence,omitempty"`
}

// Decision records an override, replacement, or mediation without overwriting declarations.
// ValueKind distinguishes version expressions from canonical package URLs. An
// omitted kind retains the version semantics of earlier inventory producers.
// Package decisions describe individual steps; their order in a document is not
// significant. Declaration.SubjectPURL anchors the complete transformation path.
type Decision struct {
	NodeID         string            `json:"node_id,omitempty"`
	DeclarationIDs []string          `json:"declaration_ids,omitempty"`
	ID             string            `json:"id"`
	Kind           string            `json:"kind"`
	ValueKind      string            `json:"value_kind,omitempty"`
	Original       string            `json:"original"`
	Effective      string            `json:"effective"`
	Context        map[string]string `json:"context,omitempty"`
	Evidence       []Reference       `json:"evidence,omitempty"`
	Native         json.RawMessage   `json:"native,omitempty"`
}

// Diagnostic describes coverage limitations instead of implying complete analysis.
type Diagnostic struct {
	Context             map[string]string      `json:"context,omitempty"`
	Severity            string                 `json:"severity,omitempty"`
	Occurrences         []DiagnosticOccurrence `json:"occurrences,omitempty"`
	OccurrenceCount     int                    `json:"occurrence_count,omitempty"`
	AttributionComplete bool                   `json:"attribution_complete,omitempty"`
	Code                string                 `json:"code"`
	Message             string                 `json:"message"`
	Ecosystem           string                 `json:"ecosystem,omitempty"`
	Category            string                 `json:"category,omitempty"`
	CoverageImpact      string                 `json:"coverage_impact,omitempty"`
	ComponentRef        string                 `json:"component_ref,omitempty"`
	POM                 string                 `json:"pom,omitempty"`
	Profile             string                 `json:"profile,omitempty"`
	UnknownConditions   []string               `json:"unknown_conditions,omitempty"`
	Evidence            []Reference            `json:"evidence,omitempty"`
}

// DiagnosticOccurrence identifies an affected dependency instance. Unknown scope
// remains empty and never proves that an issue is outside the audit policy.
type DiagnosticOccurrence struct {
	ComponentRef   string      `json:"component_ref,omitempty"`
	NodeRef        string      `json:"node_ref,omitempty"`
	DeclarationRef string      `json:"declaration_ref,omitempty"`
	Module         string      `json:"module,omitempty"`
	Scope          string      `json:"scope,omitempty"`
	DeclaredScope  string      `json:"declared_scope,omitempty"`
	EffectiveScope string      `json:"effective_scope,omitempty"`
	Evidence       []Reference `json:"evidence,omitempty"`
}

// Result is the latest published result of one analyzer (or one SBOM import).
type Result struct {
	SchemaVersion string `json:"schema_version"`
	Origin        Origin `json:"origin"`
	Status        string `json:"status"`
	// Scope is nil for the full analysis. A projected complete result must state
	// its narrower audit scope so persistence cannot imply full coverage.
	Scope       *Scope       `json:"scope,omitempty"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
	Document    Document     `json:"document"`
}

// Results is atomically published with the merged inventory by the host platform.
type Results map[string]Result

// ownDocument isolates retained evidence as well as graph containers. Projections
// and execution binding must never mutate a published analyzer result.
func ownDocument(document Document) Document {
	document.Graphs = slices.Clone(document.Graphs)
	document.Resolution = ownResolutionContext(document.Resolution)
	document.Analysis = ownAnalysis(document.Analysis)
	document.Components = ownComponents(document.Components)
	document.ProjectComponents = ownComponents(document.ProjectComponents)
	document.Nodes = slices.Clone(document.Nodes)
	for i := range document.Nodes {
		document.Nodes[i].Context = maps.Clone(document.Nodes[i].Context)
		document.Nodes[i].Evidence = ownReferences(document.Nodes[i].Evidence)
	}
	document.Relations = slices.Clone(document.Relations)
	for i := range document.Relations {
		document.Relations[i].DeclarationIDs = slices.Clone(document.Relations[i].DeclarationIDs)
		document.Relations[i].Evidence = ownReferences(document.Relations[i].Evidence)
	}
	document.Declarations = ownDeclarations(document.Declarations)
	document.Decisions = slices.Clone(document.Decisions)
	for i := range document.Decisions {
		d := &document.Decisions[i]
		d.Context = maps.Clone(d.Context)
		d.DeclarationIDs = slices.Clone(d.DeclarationIDs)
		d.Evidence = ownReferences(d.Evidence)
		d.Native = slices.Clone(d.Native)
	}
	document.Edges = slices.Clone(document.Edges)
	document.Diagnostics = NormalizeDiagnostics(document.Diagnostics)
	return document
}

func ownComponents(values []Component) []Component {
	values = slices.Clone(values)
	for i := range values {
		c := &values[i]
		c.Context = maps.Clone(c.Context)
		c.Declarations = ownDeclarations(c.Declarations)
		c.Evidence = ownReferences(c.Evidence)
		c.SourceEngines = slices.Clone(c.SourceEngines)
		c.ToolDeclarations = slices.Clone(c.ToolDeclarations)
	}
	return values
}

func ownDeclarations(values []Declaration) []Declaration {
	values = slices.Clone(values)
	for i := range values {
		d := &values[i]
		d.Context = maps.Clone(d.Context)
		d.Conditions = slices.Clone(d.Conditions)
		d.Exclusions = slices.Clone(d.Exclusions)
		d.Evidence = ownReferences(d.Evidence)
		if d.Optional != nil {
			value := *d.Optional
			d.Optional = &value
		}
	}
	return values
}

func ownReferences(values []Reference) []Reference {
	values = slices.Clone(values)
	for i := range values {
		if values[i].Location == nil {
			continue
		}
		location := *values[i].Location
		location.Line = ownCoordinate(location.Line)
		location.Column = ownCoordinate(location.Column)
		location.EndLine = ownCoordinate(location.EndLine)
		location.EndColumn = ownCoordinate(location.EndColumn)
		values[i].Location = &location
	}
	return values
}

func ownCoordinate(value *int) *int {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
