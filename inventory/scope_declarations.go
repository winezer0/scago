package inventory

// A standalone declaration identifies its declaring owner, unlike a component
// declaration whose NodeID identifies the effective target. Project owners can
// declare direct dependencies; a dependency owner's requirements are transitive.
// Unknown ownership/path remains eligible rather than proving exclusion.
func scopeOwnedDeclarations(document Document, scope Scope) []Declaration {
	nodes := map[string]Node{}
	for _, node := range document.Nodes {
		nodes[node.ID] = node
	}
	var output []Declaration
	for _, declaration := range document.Declarations {
		if scope.ExcludeDev && declaration.Scope == ScopeDevelopment {
			continue
		}
		owner, known := nodes[declaration.NodeID]
		if scope.DirectOnly && known && !owner.Project && owner.Directness != DirectnessUnknown {
			continue
		}
		output = append(output, declaration)
	}
	return output
}
