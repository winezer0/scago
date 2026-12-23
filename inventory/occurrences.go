package inventory

import "fmt"

const relationPrefix = "relation:"

// Occurrence constructs one source-local node without guessing missing coordinates.
func Occurrence(component Component, origin Origin, originalRef string, context map[string]string) Node {
	componentID := component.ID
	if componentID == "" {
		componentID = ComponentID(component, origin)
	}
	return Node{ID: identity(nodePrefix, origin.Kind, origin.AnalyzerID, originalRef, componentID, context), ComponentID: componentID, OriginalRef: originalRef, Context: context, Evidence: component.Evidence}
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

// ValidateReferences checks graph references without treating unknown packages as absent.
func ValidateReferences(document Document) error {
	components := make(map[string]bool, len(document.Components)+len(document.ProjectComponents))
	for _, component := range document.Components {
		components[component.ID] = true
	}
	for _, component := range document.ProjectComponents {
		components[component.ID] = true
	}
	nodes := make(map[string]bool, len(document.Nodes))
	for _, node := range document.Nodes {
		if !components[node.ComponentID] {
			return fmt.Errorf("node %s references missing component %s", node.ID, node.ComponentID)
		}
		if nodes[node.ID] {
			return fmt.Errorf("duplicate occurrence %s", node.ID)
		}
		nodes[node.ID] = true
	}
	declarations := make(map[string]bool)
	for _, component := range append(append([]Component(nil), document.Components...), document.ProjectComponents...) {
		for _, declaration := range component.Declarations {
			if declaration.NodeID != "" && !nodes[declaration.NodeID] {
				return fmt.Errorf("declaration %s references missing occurrence", declaration.ID)
			}
			declarations[declaration.ID] = true
		}
	}
	for _, declaration := range document.Declarations {
		if declaration.NodeID != "" && !nodes[declaration.NodeID] {
			return fmt.Errorf("declaration %s references missing occurrence", declaration.ID)
		}
		declarations[declaration.ID] = true
	}
	for _, relation := range document.Relations {
		for _, id := range relation.DeclarationIDs {
			if !declarations[id] {
				return fmt.Errorf("relation %s references missing declaration %s", relation.ID, id)
			}
		}
		if !nodes[relation.From] || !nodes[relation.To] {
			return fmt.Errorf("relation %s references missing occurrence", relation.ID)
		}
	}
	for _, decision := range document.Decisions {
		if decision.NodeID != "" && !nodes[decision.NodeID] {
			return fmt.Errorf("decision %s references missing occurrence", decision.ID)
		}
		for _, id := range decision.DeclarationIDs {
			if !declarations[id] {
				return fmt.Errorf("decision %s references missing declaration %s", decision.ID, id)
			}
		}
	}
	for _, diagnostic := range document.Diagnostics {
		for _, occurrence := range diagnostic.Occurrences {
			if occurrence.NodeRef != "" && !nodes[occurrence.NodeRef] {
				return fmt.Errorf("diagnostic %s references missing occurrence %s", diagnostic.Code, occurrence.NodeRef)
			}
			if occurrence.ComponentRef != "" && !components[occurrence.ComponentRef] {
				return fmt.Errorf("diagnostic %s references missing component %s", diagnostic.Code, occurrence.ComponentRef)
			}
			if occurrence.DeclarationRef != "" && !declarations[occurrence.DeclarationRef] {
				return fmt.Errorf("diagnostic %s references missing declaration %s", diagnostic.Code, occurrence.DeclarationRef)
			}
		}
	}
	return nil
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
	components := make(map[string]bool)
	for _, component := range document.Components {
		components[component.ID] = true
	}
	for _, component := range document.ProjectComponents {
		components[component.ID] = true
	}
	nodes := make([]Node, 0, len(document.Nodes))
	retained := make(map[string]bool)
	for _, node := range document.Nodes {
		if components[node.ComponentID] {
			nodes = append(nodes, node)
			retained[node.ID] = true
		}
	}
	relations := make([]Relation, 0, len(document.Relations))
	for _, relation := range document.Relations {
		if retained[relation.From] && retained[relation.To] {
			relations = append(relations, relation)
		}
	}
	document.Nodes, document.Relations = nodes, relations
	for i := range document.Diagnostics {
		for j := range document.Diagnostics[i].Occurrences {
			occurrence := &document.Diagnostics[i].Occurrences[j]
			if occurrence.NodeRef != "" && !retained[occurrence.NodeRef] {
				occurrence.NodeRef, occurrence.DeclarationRef = "", ""
				document.Diagnostics[i].AttributionComplete = false
			}
			if occurrence.ComponentRef != "" && !components[occurrence.ComponentRef] {
				occurrence.ComponentRef = ""
				document.Diagnostics[i].AttributionComplete = false
			}
		}
	}
	return document
}
