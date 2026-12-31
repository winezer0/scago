package inventory

// An installed occurrence may be both direct and transitive. Its incoming
// declarations belong to individual parent edges, not to every path to the node.
// Missing links remain unknown; an explicit link is excluded only when all of
// its owning edges are outside the view.
func scopeIncomingDeclarations(document Document, retained map[string]bool, scope Scope) Document {
	nodes := map[string]Node{}
	for _, node := range document.Nodes {
		nodes[node.ID] = node
	}
	linked, included := map[string]bool{}, map[string]bool{}
	var relations []Relation
	for _, relation := range document.Relations {
		owner := nodes[relation.From]
		keep := retained[relation.From] && retained[relation.To]
		if scope.DirectOnly && relation.Relationship == RelationshipDependsOn && !owner.Project && owner.Directness != DirectnessUnknown {
			keep = false
		}
		for _, id := range relation.DeclarationIDs {
			linked[id] = true
			included[id] = included[id] || keep
		}
		if keep {
			relations = append(relations, relation)
		}
	}
	for _, values := range [][]Component{document.Components, document.ProjectComponents} {
		for i := range values {
			var declarations []Declaration
			for _, declaration := range values[i].Declarations {
				if !linked[declaration.ID] || included[declaration.ID] {
					declarations = append(declarations, declaration)
				}
			}
			if len(declarations) != len(values[i].Declarations) {
				values[i].DeclaredVersion = commonDeclaredVersion(declarations)
			}
			values[i].Declarations = declarations
		}
	}
	document.Relations = relations
	return document
}
