package inventory

// WithOrigin binds a native or imported inventory to its actual host execution.
// Producer tool declarations remain untouched. Occurrences are namespaced to avoid
// collisions between CLI and SDK variants using the same native record IDs.
func WithOrigin(document Document, origin Origin) Document {
	document, _ = rebindOrigin(document, origin, nil)
	return document
}

// WithOrigin binds the complete result to its actual host execution, including
// references in result-level diagnostics. It owns all returned collections and
// preserves the producer's status and scope. Invalid input is rejected.
func (result Result) WithOrigin(origin Origin) (Result, error) {
	result, err := result.Normalize()
	if err != nil {
		return Result{}, err
	}
	result.Document, result.Diagnostics = rebindOrigin(result.Document, origin, result.Diagnostics)
	result.Origin = origin
	return result.Normalize()
}

func rebindOrigin(document Document, origin Origin, taskDiagnostics []Diagnostic) (Document, []Diagnostic) {
	document = Normalize(document)
	documentDiagnosticCount := len(document.Diagnostics)
	owned := ownDocument(Document{Diagnostics: taskDiagnostics})
	document.Diagnostics = append(document.Diagnostics, owned.Diagnostics...)
	document.Origin = origin
	graphIDs := make(map[string]string, len(document.Graphs))
	for i := range document.Graphs {
		graph := &document.Graphs[i]
		previous := graph.ID
		graph.Origin = origin
		graph.ID = GraphID(*graph)
		graphIDs[previous] = graph.ID
	}
	for i := range document.Diagnostics {
		diagnostic := &document.Diagnostics[i]
		if len(diagnostic.Evidence) == 0 {
			diagnostic.Evidence = []Reference{{NodeID: diagnostic.ComponentRef}}
		}
		diagnostic.Evidence = bindReferences(diagnostic.Evidence, origin)
	}
	componentIDs := make(map[string]string)
	bind := func(components []Component) {
		for i := range components {
			component := &components[i]
			previous := component.ID
			component.ID = ComponentID(*component, origin)
			componentIDs[previous] = component.ID
			component.Evidence = bindEvidence(component.Evidence, origin, component.BOMRef)
			for j := range component.Declarations {
				component.Declarations[j].Evidence = bindEvidence(component.Declarations[j].Evidence, origin, component.BOMRef)
			}
		}
	}
	bind(document.Components)
	bind(document.ProjectComponents)
	nodeIDs := make(map[string]string, len(document.Nodes))
	for i := range document.Nodes {
		node := &document.Nodes[i]
		if next, ok := graphIDs[node.GraphID]; ok {
			node.GraphID = next
		}
		previous := node.ID
		if next, exists := componentIDs[node.ComponentID]; exists {
			node.ComponentID = next
		}
		node.ID = occurrenceID(*node, origin)
		node.Evidence = bindReferences(node.Evidence, origin)
		nodeIDs[previous] = node.ID
	}
	for i := range document.Relations {
		relation := &document.Relations[i]
		if next, ok := nodeIDs[relation.From]; ok {
			relation.From = next
		}
		if next, ok := nodeIDs[relation.To]; ok {
			relation.To = next
		}
		relation.ID = identity(relationPrefix, relation.From, relation.To, relation.Relationship)
		relation.Evidence = bindReferences(relation.Evidence, origin)
	}
	declarationIDs := make(map[string]string)
	bindDeclarations := func(declarations []Declaration, componentID string) {
		for i := range declarations {
			declaration := &declarations[i]
			previous := declaration.ID
			if next, ok := nodeIDs[declaration.NodeID]; ok {
				declaration.NodeID = next
			}
			declaration.Evidence = bindEvidence(declaration.Evidence, origin, "")
			declaration.ID = DeclarationID(componentID, *declaration)
			if componentID == "" {
				declaration.ID = ""
				declaration.ID = NormalizeStandaloneDeclarations([]Declaration{*declaration})[0].ID
			}
			declarationIDs[previous] = declaration.ID
		}
	}
	for i := range document.Components {
		bindDeclarations(document.Components[i].Declarations, document.Components[i].ID)
	}
	for i := range document.ProjectComponents {
		bindDeclarations(document.ProjectComponents[i].Declarations, document.ProjectComponents[i].ID)
	}
	bindDeclarations(document.Declarations, "")
	for i := range document.Relations {
		document.Relations[i].DeclarationIDs = append([]string(nil), document.Relations[i].DeclarationIDs...)
		for j, id := range document.Relations[i].DeclarationIDs {
			if next, ok := declarationIDs[id]; ok {
				document.Relations[i].DeclarationIDs[j] = next
			}
		}
	}
	for i := range document.Decisions {
		decision := &document.Decisions[i]
		if next, ok := nodeIDs[decision.NodeID]; ok {
			decision.NodeID = next
		}
		decision.DeclarationIDs = append([]string(nil), decision.DeclarationIDs...)
		for j, id := range decision.DeclarationIDs {
			if next, ok := declarationIDs[id]; ok {
				decision.DeclarationIDs[j] = next
			}
		}
		document.Decisions[i].Evidence = bindReferences(document.Decisions[i].Evidence, origin)
		document.Decisions[i].ID = decisionID(document.Decisions[i])
	}
	for i := range document.Diagnostics {
		if next, ok := componentIDs[document.Diagnostics[i].ComponentRef]; ok {
			document.Diagnostics[i].ComponentRef = next
		}
		for j := range document.Diagnostics[i].Occurrences {
			occurrence := &document.Diagnostics[i].Occurrences[j]
			if next, ok := nodeIDs[occurrence.NodeRef]; ok {
				occurrence.NodeRef = next
			}
			if next, ok := componentIDs[occurrence.ComponentRef]; ok {
				occurrence.ComponentRef = next
			}
			if next, ok := declarationIDs[occurrence.DeclarationRef]; ok {
				occurrence.DeclarationRef = next
			}
			occurrence.Evidence = bindReferences(occurrence.Evidence, origin)
		}
	}
	taskDiagnostics = document.Diagnostics[documentDiagnosticCount:]
	document.Diagnostics = document.Diagnostics[:documentDiagnosticCount]
	return document, taskDiagnostics
}

func bindReferences(references []Reference, origin Origin) []Reference {
	result := append([]Reference(nil), references...)
	for i := range result {
		result[i].AnalyzerID = origin.AnalyzerID
		result[i].RunID = origin.RunID
		if result[i].InputSnapshot == "" {
			result[i].InputSnapshot = origin.InputSnapshot
			if result[i].InputSnapshot == "" {
				result[i].InputSnapshot = origin.InputFingerprint
			}
		}
	}
	return result
}

// bindEvidence supplies execution attribution only when a fact has no native
// evidence. Do this before declaration identities and their links are rebound.
func bindEvidence(references []Reference, origin Origin, nodeID string) []Reference {
	if len(references) == 0 {
		references = []Reference{{NodeID: nodeID}}
	}
	return bindReferences(references, origin)
}
