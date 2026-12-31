package inventory

import "maps"

const relationPrefix = "relation:"

// Occurrence constructs one source-local node without guessing missing coordinates.
func Occurrence(component Component, origin Origin, originalRef string, context map[string]string) Node {
	componentID := component.ID
	if componentID == "" {
		componentID = ComponentID(component, origin)
	}
	node := Node{Purpose: component.Context[ContextPurpose], ComponentID: componentID, OriginalRef: originalRef, Context: context, Evidence: component.Evidence}
	node.ID = occurrenceID(node, origin)
	return node
}

func occurrenceID(node Node, origin Origin) string {
	graphID := node.GraphID
	if graphID == "" {
		graphID = graphForContext(origin, node.Context).ID
	}
	return identity(nodePrefix, graphID, node.OriginalRef, node.ComponentID, identityContext(node.Context), node.Project, node.Purpose)
}

// Dependency constructs a deterministic relationship between original occurrences.
func Dependency(from, to string) Relation {
	return Relation{ID: identity(relationPrefix, from, to, RelationshipDependsOn), From: from, To: to, Relationship: RelationshipDependsOn}
}

// PackageEdges is a compatibility projection for consumers that query by package URL.
// It must never be used to reconstruct one analyzer's occurrence paths after a merge.
func PackageEdges(document Document) []Edge {
	components := make(map[string]string, len(document.Components)+len(document.ProjectComponents))
	for _, component := range document.Components {
		components[component.ID] = ProjectComponentReference(component)
	}
	for _, component := range document.ProjectComponents {
		components[component.ID] = ProjectComponentReference(component)
	}
	nodes := make(map[string]string, len(document.Nodes))
	for _, node := range document.Nodes {
		nodes[node.ID] = components[node.ComponentID]
	}
	edges := make([]Edge, 0, len(document.Relations))
	for _, relation := range document.Relations {
		if nodes[relation.From] != "" && nodes[relation.To] != "" {
			edges = append(edges, Edge{From: nodes[relation.From], To: nodes[relation.To], Relationship: relation.Relationship})
		}
	}
	return NormalizeEdges(edges)
}

// StandardProjection expands occurrences so a standard BOM can express distinct paths.
// Full declaration and resolution evidence remains in the internal document.
func StandardProjection(document Document) Document {
	if len(document.Nodes) == 0 {
		return document
	}
	components := make(map[string]Component, len(document.Components)+len(document.ProjectComponents))
	for _, component := range document.Components {
		components[component.ID] = component
	}
	for _, component := range document.ProjectComponents {
		components[component.ID] = component
	}
	projection := document
	projection.Components, projection.ProjectComponents, projection.Edges = nil, nil, nil
	projection.ProjectPURL = ""
	counts := make(map[string]int, len(document.Nodes))
	refs := make(map[string]string, len(document.Nodes))
	for _, node := range document.Nodes {
		counts[node.OriginalRef]++
	}
	for _, node := range document.Nodes {
		ref := node.OriginalRef
		if ref == "" || counts[ref] > 1 {
			ref = node.ID
		}
		refs[node.ID] = ref
	}
	for _, node := range document.Nodes {
		component, exists := components[node.ComponentID]
		if !exists {
			continue
		}
		component.BOMRef = refs[node.ID]
		if node.Purpose != "" {
			component.Context = maps.Clone(component.Context)
			if component.Context == nil {
				component.Context = map[string]string{}
			}
			component.Context[ContextPurpose] = node.Purpose
		}
		if len(node.Evidence) > 0 {
			component.Evidence = append([]Reference(nil), node.Evidence...)
		}
		if node.Project {
			projection.ProjectComponents = append(projection.ProjectComponents, component)
		} else {
			projection.Components = append(projection.Components, component)
		}
	}
	for _, relation := range document.Relations {
		projection.Edges = append(projection.Edges, Edge{From: refs[relation.From], To: refs[relation.To], Relationship: relation.Relationship})
	}
	return projection
}

// RetainGraph removes occurrences whose component was explicitly filtered out.
func RetainGraph(document Document) Document {
	document = ownDocument(document)
	components := make(map[string]bool)
	for _, component := range document.Components {
		components[component.ID] = true
	}
	for _, component := range document.ProjectComponents {
		components[component.ID] = true
	}
	retained := make(map[string]bool)
	for _, node := range document.Nodes {
		if components[node.ComponentID] {
			retained[node.ID] = true
		}
	}
	document = retainOccurrences(document, retained)
	document.Diagnostics = clearDiagnosticLinks(document.Diagnostics, document)
	return document
}

func retainOccurrences(document Document, retained map[string]bool) Document {
	var nodes []Node
	for _, node := range document.Nodes {
		if retained[node.ID] {
			nodes = append(nodes, node)
		}
	}
	keepDeclarations := func(values []Declaration) []Declaration {
		var output []Declaration
		for _, d := range values {
			if d.NodeID == "" || retained[d.NodeID] {
				output = append(output, d)
			}
		}
		return output
	}
	for _, values := range [][]Component{document.Components, document.ProjectComponents} {
		for i := range values {
			declarations := keepDeclarations(values[i].Declarations)
			if len(declarations) != len(values[i].Declarations) {
				values[i].DeclaredVersion = commonDeclaredVersion(declarations)
			}
			values[i].Declarations = declarations
		}
	}
	document.Declarations = keepDeclarations(document.Declarations)
	declarations := map[string]bool{}
	for _, record := range declarationsIn(document) {
		declarations[record.value.ID] = true
	}
	keepIDs := func(ids []string) []string {
		var output []string
		for _, id := range ids {
			if declarations[id] {
				output = append(output, id)
			}
		}
		return output
	}
	relations := make([]Relation, 0, len(document.Relations))
	for _, relation := range document.Relations {
		if retained[relation.From] && retained[relation.To] {
			relation.DeclarationIDs = keepIDs(relation.DeclarationIDs)
			relations = append(relations, relation)
		}
	}
	document.Nodes, document.Relations = nodes, relations
	var decisions []Decision
	for _, decision := range document.Decisions {
		if decision.NodeID != "" && !retained[decision.NodeID] {
			continue
		}
		ids := keepIDs(decision.DeclarationIDs)
		if len(decision.DeclarationIDs) > 0 && len(ids) == 0 {
			continue
		}
		decision.DeclarationIDs = ids
		decisions = append(decisions, decision)
	}
	document.Decisions = decisions
	document.Edges = PackageEdges(document)
	return document
}

func clearDiagnosticLinks(diagnostics []Diagnostic, document Document) []Diagnostic {
	diagnostics = NormalizeDiagnostics(diagnostics)
	nodes, components, declarations := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, node := range document.Nodes {
		nodes[node.ID] = true
	}
	for _, values := range [][]Component{document.Components, document.ProjectComponents} {
		for _, component := range values {
			components[component.ID] = true
		}
	}
	for _, record := range declarationsIn(document) {
		declarations[record.value.ID] = true
	}
	for i := range diagnostics {
		for j := range diagnostics[i].Occurrences {
			occurrence := &diagnostics[i].Occurrences[j]
			if occurrence.NodeRef != "" && !nodes[occurrence.NodeRef] {
				occurrence.NodeRef, occurrence.DeclarationRef = "", ""
				diagnostics[i].AttributionComplete = false
			}
			if occurrence.ComponentRef != "" && !components[occurrence.ComponentRef] {
				occurrence.ComponentRef = ""
				diagnostics[i].AttributionComplete = false
			}
			if occurrence.DeclarationRef != "" && !declarations[occurrence.DeclarationRef] {
				occurrence.DeclarationRef = ""
				diagnostics[i].AttributionComplete = false
			}
		}
	}
	return diagnostics
}
