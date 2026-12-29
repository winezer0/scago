package inventory

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	packageurl "github.com/package-url/packageurl-go"
	"sort"
	"strings"
)

const (
	componentPrefix     = "component:"
	nodePrefix          = "node:"
	queryPrefix         = "query:"
	declarationPrefix   = "declaration:"
	decisionPrefix      = "decision:"
	diagnosticPrefix    = "diagnostic:"
	identityDigestBytes = 8
)

var ErrSchema = errors.New("unsupported inventory schema version")

// CanonicalPURL canonicalizes valid package URLs while retaining unknown references.
func CanonicalPURL(value string) string { return canonicalProjectPURL(value) }

func identity(prefix string, values ...any) string {
	encoded, _ := json.Marshal(values) // Values are JSON primitives and model records only.
	digest := sha256.Sum256(encoded)
	// A 64-bit prefix of SHA-256 keeps generated inventory IDs to 16 hex characters.
	return prefix + hex.EncodeToString(digest[:identityDigestBytes])
}

// ComponentID includes canonical qualifiers and matching-relevant instance context.
// Missing PURLs are scoped by source and original reference, never by a display name alone.
func ComponentID(component Component, origin Origin) string {
	if component.PURL != "" {
		return identity(componentPrefix, CanonicalPURL(component.PURL), identityContext(component.Context))
	}
	return identity(componentPrefix, origin.Kind, origin.AnalyzerID, origin.InputFingerprint, component.BOMRef, component.Namespace, component.Name, component.Version, identityContext(component.Context))
}

// QueryID identifies one concrete query, preserving the context of its originating component.
func QueryID(component Component, version string) string {
	purl := CanonicalPURL(component.PURL)
	if parsed, err := packageurl.FromString(purl); err == nil {
		parsed.Version = ""
		purl = parsed.ToString()
	}
	return identity(queryPrefix, purl, version, identityContext(component.Context))
}

// Normalize assigns stable identities without dropping unsupported or versionless nodes.
// It owns its slices and does not change the caller's evidence or component records.
func Normalize(document Document) Document {
	document = ownDocument(document)
	document = NormalizeProjectRoots(document)
	document.SchemaVersion, document.Format = SchemaVersion, FormatJSON
	document.Diagnostics = NormalizeDiagnostics(document.Diagnostics)
	document.Components = normalizeComponents(document.Components, document.Origin)
	document.Components = consolidateComponents(document.Components, document.Origin)
	document.ProjectComponents = normalizeComponents(document.ProjectComponents, document.Origin)
	document.Nodes = append([]Node(nil), document.Nodes...)
	document.Relations = append([]Relation(nil), document.Relations...)
	document.Declarations = NormalizeStandaloneDeclarations(document.Declarations)
	document.Decisions = append([]Decision(nil), document.Decisions...)
	for i := range document.Decisions {
		document.Decisions[i].ValueKind = decisionValueKind(document.Decisions[i])
		if document.Decisions[i].ID == "" {
			document.Decisions[i].ID = decisionID(document.Decisions[i])
		}
	}
	if len(document.Nodes) == 0 {
		nodesByRef := make(map[string]string)
		for _, component := range document.ProjectComponents {
			node := Occurrence(component, document.Origin, firstReference(component), nil)
			node.Project = true
			node.ID = occurrenceID(node, document.Origin)
			document.Nodes = append(document.Nodes, node)
			nodesByRef[component.PURL], nodesByRef[component.BOMRef] = node.ID, node.ID
		}
		for _, component := range document.Components {
			node := Occurrence(component, document.Origin, firstReference(component), nil)
			if component.Direct {
				node.Directness = DirectnessDirect
			}
			document.Nodes = append(document.Nodes, node)
			if component.PURL != "" {
				nodesByRef[component.PURL] = node.ID
			}
			if component.BOMRef != "" {
				nodesByRef[component.BOMRef] = node.ID
			}
		}
		for _, edge := range document.Edges {
			if nodesByRef[edge.From] != "" && nodesByRef[edge.To] != "" {
				document.Relations = append(document.Relations, Dependency(nodesByRef[edge.From], nodesByRef[edge.To]))
			}
		}
	}
	document.ProjectComponents = consolidateComponents(document.ProjectComponents, document.Origin)
	document = separateProjectFacts(document)
	document = diagnoseIdentities(document)
	declarationsByNode := make(map[string][]string)
	parents := make(map[string]map[string]bool)
	for _, relation := range document.Relations {
		if parents[relation.To] == nil {
			parents[relation.To] = map[string]bool{}
		}
		parents[relation.To][relation.From] = true
	}
	for _, component := range append(append([]Component(nil), document.Components...), document.ProjectComponents...) {
		for _, declaration := range component.Declarations {
			if declaration.NodeID != "" {
				declarationsByNode[declaration.NodeID] = append(declarationsByNode[declaration.NodeID], declaration.ID)
			}
		}
	}
	for i := range document.Relations {
		relation := &document.Relations[i]
		if relation.ID == "" {
			relation.ID = identity(relationPrefix, relation.From, relation.To, relation.Relationship)
		}
		if len(relation.DeclarationIDs) == 0 && len(parents[relation.To]) == 1 {
			relation.DeclarationIDs = append([]string(nil), declarationsByNode[relation.To]...)
		}
	}
	document.Relations = normalizeRelations(document.Relations)
	document.Decisions = distinctEvidence[Decision](nil, document.Decisions)
	sort.Slice(document.Decisions, func(i, j int) bool { return document.Decisions[i].ID < document.Decisions[j].ID })
	sort.Slice(document.Relations, func(i, j int) bool { return document.Relations[i].ID < document.Relations[j].ID })
	if len(document.Edges) == 0 && len(document.Relations) > 0 {
		document.Edges = PackageEdges(document)
	}
	return normalizeGraphContext(document)
}

func firstReference(component Component) string {
	if component.BOMRef != "" {
		return component.BOMRef
	}
	if component.PURL != "" {
		return component.PURL
	}
	return component.ID
}

func normalizeComponents(components []Component, origin Origin) []Component {
	output := append([]Component(nil), components...)
	for index := range output {
		component := &output[index]
		component.PURL = CanonicalPURL(component.PURL)
		if component.ID == "" {
			component.ID = ComponentID(*component, origin)
		}
		component.Evidence = append([]Reference(nil), component.Evidence...)
		component.Declarations = append([]Declaration(nil), component.Declarations...)
		if component.DeclaredVersion != "" && len(component.Declarations) == 0 {
			component.Declarations = []Declaration{{Version: component.DeclaredVersion, Scope: component.Scope, Evidence: component.Evidence}}
		}
		for i := range component.Declarations {
			declaration := &component.Declarations[i]
			declaration.Evidence = append([]Reference(nil), declaration.Evidence...)
			if declaration.ID == "" {
				declaration.ID = DeclarationID(component.ID, *declaration)
			}
		}
	}
	for i := range output {
		output[i].Declarations = distinctEvidence[Declaration](nil, output[i].Declarations)
		sort.SliceStable(output[i].Declarations, func(a, b int) bool { return output[i].Declarations[a].ID < output[i].Declarations[b].ID })
	}
	return output
}

// consolidateComponents merges only identical package identities. Conflicting
// explicit IDs remain separate so validation reports them instead of losing facts.
func consolidateComponents(values []Component, origin Origin) []Component {
	var output []Component
	seen := map[string]int{}
	for _, component := range values {
		key := component.ID + "\x00" + ComponentID(component, origin)
		if index, ok := seen[key]; ok {
			MergeComponentEvidence(&output[index], component)
			continue
		}
		seen[key] = len(output)
		output = append(output, component)
	}
	return output
}

// Marshal preserves full internal evidence; standard SBOM exports are intentionally narrower.
func Marshal(document Document) ([]byte, error) {
	if document.SchemaVersion != "" && document.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("%w: %q", ErrSchema, document.SchemaVersion)
	}
	document = Normalize(document)
	if err := validateDocument(document); err != nil {
		return nil, err
	}
	return json.Marshal(document)
}

// Unmarshal rejects unknown schemas rather than guessing a possibly lossy conversion.
func Unmarshal(data []byte) (Document, error) {
	var document Document
	if err := json.Unmarshal(data, &document); err != nil {
		return Document{}, err
	}
	if document.SchemaVersion != SchemaVersion {
		return Document{}, fmt.Errorf("%w: %q", ErrSchema, document.SchemaVersion)
	}
	if err := validateGraphContext(document); err != nil {
		return Document{}, err
	}
	document = Normalize(document)
	if err := validateDocument(document); err != nil {
		return Document{}, err
	}
	return document, nil
}

func validateDocument(document Document) error {
	if err := document.Resolution.validate(); err != nil {
		return err
	}
	if err := document.Analysis.validate(); err != nil {
		return err
	}
	if err := ValidateReferences(document); err != nil {
		return err
	}
	if len(document.Components)+len(document.ProjectComponents) > DefaultMaxComponents || len(document.Nodes) > DefaultMaxNodes || len(document.Relations) > DefaultMaxEdges || len(declarationsIn(document)) > DefaultMaxEdges || len(document.Decisions) > DefaultMaxEdges {
		return fmt.Errorf("inventory exceeds graph limits")
	}
	return nil
}

// Merge combines matching identities and preserves all original declarations and evidence.
// Independent results remain authoritative for per-analyzer dependency paths.
func Merge(results Results) Document {
	document := Document{Source: SourceGenerated}
	keys := make([]string, 0, len(results))
	for key := range results {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	components := make(map[string]int)
	for _, key := range keys {
		result := results[key]
		if result.Status == StatusFailed {
			document.Diagnostics = append(document.Diagnostics, result.Diagnostics...)
			continue
		}
		input := result.Document
		input.Diagnostics = append(append([]Diagnostic(nil), input.Diagnostics...), result.Diagnostics...)
		input.Origin = result.Origin
		input = WithOrigin(input, result.Origin)
		document.ProjectComponents = append(document.ProjectComponents, input.ProjectComponents...)
		document.Edges = append(document.Edges, input.Edges...)
		document.Nodes = append(document.Nodes, input.Nodes...)
		document.Graphs = append(document.Graphs, input.Graphs...)
		document.Relations = append(document.Relations, input.Relations...)
		document.Declarations = append(document.Declarations, input.Declarations...)
		document.Decisions = append(document.Decisions, input.Decisions...)
		document.Diagnostics = append(document.Diagnostics, input.Diagnostics...)
		for _, component := range input.Components {
			reference := Reference{AnalyzerID: key, RunID: result.Origin.RunID, NodeID: component.BOMRef, InputSnapshot: result.Origin.InputSnapshot}
			component.Evidence = append(append([]Reference(nil), component.Evidence...), reference)
			component.SourceEngines = []string{key}
			for i := range component.Declarations {
				component.Declarations[i].Evidence = append(append([]Reference(nil), component.Declarations[i].Evidence...), reference)
			}
			if index, exists := components[component.ID]; exists {
				target := &document.Components[index]
				MergeComponentEvidence(target, component)
				continue
			}
			components[component.ID] = len(document.Components)
			document.Components = append(document.Components, component)
		}
	}
	sort.Slice(document.Components, func(i, j int) bool { return strings.Compare(document.Components[i].ID, document.Components[j].ID) < 0 })
	document.Edges = NormalizeEdges(document.Edges)
	return Normalize(document)
}

func identityContext(context map[string]string) map[string]string {
	if len(context) == 0 {
		return nil
	}
	// Usage belongs to occurrences. It must not split a package/query identity
	// or make a consumed source module look like a distinct external library.
	if _, exists := context[ContextPurpose]; !exists {
		return context
	}
	output := make(map[string]string, len(context)-1)
	for key, value := range context {
		if key != ContextPurpose {
			output[key] = value
		}
	}
	if len(output) == 0 {
		return nil
	}
	return output
}

// DeclarationID identifies one declaration within its component and occurrence context.
func DeclarationID(componentID string, declaration Declaration) string {
	return identity(declarationPrefix, componentID, declaration.NodeID, declaration.SubjectPURL, declaration.Version, declaration.Scope, declaration.DeclaredScope, declaration.EffectiveScope, declaration.Optional, declaration.Conditions, declaration.Exclusions, declaration.Evidence)
}

func decisionID(d Decision) string {
	return identity(decisionPrefix, d.Kind, decisionValueKind(d), d.NodeID, d.DeclarationIDs, d.Original, d.Effective, d.Context, d.Evidence, d.Native)
}
