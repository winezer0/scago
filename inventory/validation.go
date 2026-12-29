package inventory

import "fmt"

// declarationRecord keeps the container identity separate from a standalone
// declaration's owner occurrence (which is not its effective dependency).
type declarationRecord struct {
	value     Declaration
	component string
}

func declarationsIn(document Document) []declarationRecord {
	var records []declarationRecord
	for _, components := range [][]Component{document.Components, document.ProjectComponents} {
		for _, component := range components {
			for _, declaration := range component.Declarations {
				records = append(records, declarationRecord{declaration, component.ID})
			}
		}
	}
	for _, declaration := range document.Declarations {
		records = append(records, declarationRecord{value: declaration})
	}
	return records
}

type graphReferences struct {
	graphs       map[string]Graph
	components   map[string]bool
	nodes        map[string]Node
	declarations map[string]declarationRecord
}

func uniqueID(seen map[string]bool, kind, id string) error {
	if id == "" {
		return fmt.Errorf("%s has an empty ID", kind)
	}
	if seen[id] {
		return fmt.Errorf("duplicate %s %s", kind, id)
	}
	seen[id] = true
	return nil
}

// ValidateReferences checks unique identities and the ownership of all explicit
// graph links. Unknown package identities and unlinked rule observations remain
// valid; an existing reference to a different module's instance does not.
func ValidateReferences(document Document) error {
	if err := validateGraphContext(document); err != nil {
		return err
	}
	refs := graphReferences{graphs: map[string]Graph{}, components: map[string]bool{}, nodes: map[string]Node{}, declarations: map[string]declarationRecord{}}
	for _, graph := range document.Graphs {
		refs.graphs[graph.ID] = graph
	}
	for _, components := range [][]Component{document.Components, document.ProjectComponents} {
		for _, component := range components {
			if err := uniqueID(refs.components, "component", component.ID); err != nil {
				return err
			}
		}
	}
	seen := map[string]bool{}
	for _, node := range document.Nodes {
		if err := uniqueID(seen, "occurrence", node.ID); err != nil {
			return err
		}
		if !refs.components[node.ComponentID] {
			return fmt.Errorf("node %s references missing component %s", node.ID, node.ComponentID)
		}
		refs.nodes[node.ID] = node
	}
	seen = map[string]bool{}
	for _, record := range declarationsIn(document) {
		d := record.value
		if err := uniqueID(seen, "declaration", d.ID); err != nil {
			return err
		}
		if d.NodeID != "" {
			node, ok := refs.nodes[d.NodeID]
			if !ok {
				return fmt.Errorf("declaration %s references missing occurrence", d.ID)
			}
			if record.component != "" && node.ComponentID != record.component {
				return fmt.Errorf("declaration %s belongs to another component", d.ID)
			}
			if err := graphContextMatches(refs.graphs[node.GraphID], d.Context); err != nil {
				return fmt.Errorf("declaration %s: %w", d.ID, err)
			}
		}
		refs.declarations[d.ID] = record
	}
	seen = map[string]bool{}
	for _, relation := range document.Relations {
		if err := uniqueID(seen, "relation", relation.ID); err != nil {
			return err
		}
		if _, ok := refs.nodes[relation.From]; !ok {
			return fmt.Errorf("relation %s references missing source occurrence", relation.ID)
		}
		if _, ok := refs.nodes[relation.To]; !ok {
			return fmt.Errorf("relation %s references missing target occurrence", relation.ID)
		}
		if err := refs.linkedDeclarations(relation.DeclarationIDs, relation.To, true); err != nil {
			return fmt.Errorf("relation %s: %w", relation.ID, err)
		}
		if refs.nodes[relation.From].GraphID != refs.nodes[relation.To].GraphID {
			return fmt.Errorf(relationGraphMismatch, relation.ID)
		}
		if relation.Relationship == RelationshipDependsOn && refs.nodes[relation.From].Project && refs.nodes[relation.To].Directness == DirectnessTransitive {
			return fmt.Errorf(relationDirectnessMismatch, relation.ID)
		}
	}
	seen = map[string]bool{}
	for _, decision := range document.Decisions {
		if err := validateDecisionValues(decision); err != nil {
			return fmt.Errorf("decision %s: %w", decision.ID, err)
		}
		if err := uniqueID(seen, "decision", decision.ID); err != nil {
			return err
		}
		if decision.NodeID != "" {
			if _, ok := refs.nodes[decision.NodeID]; !ok {
				return fmt.Errorf("decision %s references missing occurrence", decision.ID)
			}
			if err := graphContextMatches(refs.graphs[refs.nodes[decision.NodeID].GraphID], decision.Context); err != nil {
				return fmt.Errorf("decision %s: %w", decision.ID, err)
			}
		}
		if err := refs.linkedDeclarations(decision.DeclarationIDs, decision.NodeID, false); err != nil {
			return fmt.Errorf("decision %s: %w", decision.ID, err)
		}
	}
	return refs.diagnostics(document.Diagnostics)
}

func (refs graphReferences) linkedDeclarations(ids []string, node string, effective bool) error {
	for _, id := range ids {
		record, ok := refs.declarations[id]
		if !ok {
			return fmt.Errorf("missing declaration %s", id)
		}
		if effective && record.component == "" {
			return fmt.Errorf("standalone declaration %s is not an effective edge", id)
		}
		if record.value.NodeID != "" && record.value.NodeID != node {
			return fmt.Errorf("declaration %s belongs to another occurrence", id)
		}
	}
	return nil
}

func (refs graphReferences) diagnostics(diagnostics []Diagnostic) error {
	for _, diagnostic := range diagnostics {
		for _, occurrence := range diagnostic.Occurrences {
			if err := refs.diagnosticOccurrence(occurrence); err != nil {
				return fmt.Errorf("diagnostic %s: %w", diagnostic.Code, err)
			}
		}
	}
	return nil
}

func (refs graphReferences) diagnosticOccurrence(o DiagnosticOccurrence) error {
	if o.ComponentRef != "" && !refs.components[o.ComponentRef] {
		return fmt.Errorf("missing component %s", o.ComponentRef)
	}
	if o.NodeRef != "" {
		node, ok := refs.nodes[o.NodeRef]
		if !ok {
			return fmt.Errorf("missing occurrence %s", o.NodeRef)
		}
		if o.ComponentRef != "" && o.ComponentRef != node.ComponentID {
			return fmt.Errorf("occurrence %s belongs to another component", o.NodeRef)
		}
		if o.Module != "" && node.Context[ContextModule] != "" && o.Module != node.Context[ContextModule] {
			return fmt.Errorf("occurrence %s belongs to another module", o.NodeRef)
		}
	}
	if o.DeclarationRef == "" {
		return nil
	}
	record, ok := refs.declarations[o.DeclarationRef]
	if !ok {
		return fmt.Errorf("missing declaration %s", o.DeclarationRef)
	}
	if o.NodeRef != "" && record.value.NodeID != "" && record.value.NodeID != o.NodeRef {
		return fmt.Errorf("declaration %s belongs to another occurrence", o.DeclarationRef)
	}
	if o.ComponentRef != "" && record.component != "" && record.component != o.ComponentRef {
		return fmt.Errorf("declaration %s belongs to another component", o.DeclarationRef)
	}
	return nil
}
