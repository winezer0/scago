package inventory

import (
	"fmt"
	"sort"
)

const (
	ContextEntry                = "entry"
	ContextScenario             = "scenario"
	DirectnessUnknown           = "unknown"
	DirectnessDirect            = "direct"
	DirectnessTransitive        = "transitive"
	DiagnosticDirectnessUnknown = "directness_unknown"
	directnessUnknownMessage    = "Dependency directness is unknown; the component is retained in the direct-only view."
	graphPrefix                 = "graph:"
	graphOriginMismatch         = "graph %s has a different execution origin"
	missingOccurrenceGraph      = "node %s references missing graph %s"
	invalidOccurrenceDirectness = "node %s has invalid directness %q"
	graphContextMismatch        = "%s crosses graph boundary"
	relationGraphMismatch       = "relation %s crosses graph boundary"
	relationDirectnessMismatch  = "relation %s contradicts target directness"
)

// Graph identifies an independently resolved occurrence graph. Entry and Module
// are source paths; Scenario identifies one target/profile hypothesis.
type Graph struct {
	ID       string `json:"id"`
	Origin   Origin `json:"origin"`
	Entry    string `json:"entry,omitempty"`
	Module   string `json:"module,omitempty"`
	Scenario string `json:"scenario,omitempty"`
	// OriginalRef distinguishes native graphs whose target hypothesis is unknown.
	// It is producer-local evidence, not a synthetic activation condition.
	OriginalRef string `json:"original_ref,omitempty"`
}

// GraphID namespaces graph ownership by execution and source/target boundaries.
func GraphID(graph Graph) string {
	return identity(graphPrefix, graph.Origin, graph.Entry, graph.Module, graph.Scenario, graph.OriginalRef)
}

func graphForContext(origin Origin, context map[string]string) Graph {
	graph := Graph{Origin: origin, Entry: context[ContextEntry], Module: context[ContextModule], Scenario: context[ContextScenario]}
	graph.ID = GraphID(graph)
	return graph
}

// normalizeGraphContext completes in-memory builders. Explicit foreign graph IDs
// are preserved for validation; serialized older schemas are never upgraded.
func normalizeGraphContext(document Document) Document {
	graphs := map[string]Graph{}
	for _, graph := range document.Graphs {
		graphs[graph.ID] = graph
	}
	for i := range document.Nodes {
		node := &document.Nodes[i]
		if node.GraphID == "" {
			graph := graphForContext(document.Origin, node.Context)
			node.GraphID = graph.ID
			if _, exists := graphs[graph.ID]; !exists {
				graphs[graph.ID] = graph
				document.Graphs = append(document.Graphs, graph)
			}
		}
	}
	sort.Slice(document.Graphs, func(i, j int) bool { return document.Graphs[i].ID < document.Graphs[j].ID })
	projects, direct := map[string]bool{}, map[string]bool{}
	for _, node := range document.Nodes {
		projects[node.ID] = node.Project
	}
	for _, relation := range document.Relations {
		if relation.Relationship == RelationshipDependsOn && projects[relation.From] {
			direct[relation.To] = true
		}
	}
	reachable := reachableOccurrences(document, nil)
	for i := range document.Nodes {
		node := &document.Nodes[i]
		if node.Directness != "" {
			continue
		}
		node.Directness = DirectnessUnknown
		if !node.Project && direct[node.ID] {
			node.Directness = DirectnessDirect
		} else if !node.Project && reachable[node.ID] {
			node.Directness = DirectnessTransitive
		}
	}
	return document
}

func validateGraphContext(document Document) error {
	graphs, seen := map[string]Graph{}, map[string]bool{}
	for _, graph := range document.Graphs {
		if err := uniqueID(seen, "graph", graph.ID); err != nil {
			return err
		}
		if document.Origin != (Origin{}) && graph.Origin != document.Origin {
			return fmt.Errorf(graphOriginMismatch, graph.ID)
		}
		graphs[graph.ID] = graph
	}
	for _, node := range document.Nodes {
		graph, ok := graphs[node.GraphID]
		if !ok {
			return fmt.Errorf(missingOccurrenceGraph, node.ID, node.GraphID)
		}
		if err := graphContextMatches(graph, node.Context); err != nil {
			return fmt.Errorf("node %s: %w", node.ID, err)
		}
		if node.Purpose != "" && node.Purpose != PurposeDependency && node.Purpose != PurposeBuildTool {
			return fmt.Errorf(invalidOccurrencePurpose, node.ID, node.Purpose)
		}
		switch node.Directness {
		case DirectnessUnknown, DirectnessDirect, DirectnessTransitive:
		default:
			return fmt.Errorf(invalidOccurrenceDirectness, node.ID, node.Directness)
		}
	}
	return nil
}

func graphContextMatches(graph Graph, context map[string]string) error {
	for key, expected := range map[string]string{ContextModule: graph.Module, ContextEntry: graph.Entry, ContextScenario: graph.Scenario} {
		if value, specified := context[key]; specified && value != expected {
			return fmt.Errorf(graphContextMismatch, key)
		}
	}
	return nil
}

func unknownDirectnessDiagnostics(document Document) []Diagnostic {
	var diagnostics []Diagnostic
	for _, node := range document.Nodes {
		if node.Project || node.Directness != DirectnessUnknown {
			continue
		}
		diagnostics = append(diagnostics, Diagnostic{Code: DiagnosticDirectnessUnknown, Message: directnessUnknownMessage,
			Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete, ComponentRef: node.ComponentID, AttributionComplete: true,
			Occurrences: []DiagnosticOccurrence{{NodeRef: node.ID, ComponentRef: node.ComponentID, Module: node.Context[ContextModule]}}})
	}
	return diagnostics
}
