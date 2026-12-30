package inventory

import packageurl "github.com/package-url/packageurl-go"

// matchingOccurrences selects dependency roles before projecting package facts.
// A source root and its consumed occurrences may share one stored component.
// Only the root display identity loses its version; dependency IDs and paths do not.
func matchingOccurrences(document Document) Document {
	consumed := map[string]bool{}
	projects := map[string]bool{}
	roles := map[string]bool{}
	direct := map[string]bool{}
	for _, node := range document.Nodes {
		roles[node.ID] = node.Project
		if !node.Project {
			consumed[node.ComponentID] = true
			direct[node.ComponentID] = direct[node.ComponentID] || node.Directness == DirectnessDirect
		}
	}
	for _, root := range document.ProjectComponents {
		projects[root.ID] = true
	}
	var candidates []Component
	for _, component := range append(document.Components, document.ProjectComponents...) {
		if projects[component.ID] && !consumed[component.ID] {
			continue
		}
		if !IdentityComplete(component) || component.PURL == "" || component.Version == "" || component.Ecosystem == "" {
			continue
		}
		component.Declarations = matchingRoleDeclarations(component.Declarations, roles, false, true)
		if consumed[component.ID] {
			component.Direct = direct[component.ID]
		}
		candidates = append(candidates, component)
	}
	rootIDs := map[string]string{}
	for i := range document.ProjectComponents {
		root := &document.ProjectComponents[i]
		oldID := root.ID
		stripMatchingRootVersion(root)
		root.Declarations = matchingRoleDeclarations(root.Declarations, roles, true, !consumed[oldID])
		root.ID = ComponentID(*root, document.Origin)
		rootIDs[oldID] = root.ID
	}
	for i := range document.Nodes {
		node := &document.Nodes[i]
		if node.Project && rootIDs[node.ComponentID] != "" {
			node.ComponentID = rootIDs[node.ComponentID]
		}
	}
	// Different source versions share one versionless display identity. Their
	// project occurrences remain independent and still own their declarations.
	document.ProjectComponents = consolidateComponents(document.ProjectComponents, document.Origin)
	document.Components = consolidateComponents(candidates, document.Origin)
	document.Diagnostics = matchingRootDiagnostics(document.Diagnostics, rootIDs, roles, consumed)
	document.ProjectPURL = ""
	document = NormalizeProjectRoots(document)
	return RetainGraph(document)
}

func stripMatchingRootVersion(root *Component) {
	if parsed, err := packageurl.FromString(root.PURL); err == nil && parsed.Version != "" {
		parsed.Version = ""
		root.PURL = parsed.ToString()
	}
	root.Version, root.DeclaredVersion, root.VersionSource = "", "", ""
}

func matchingRoleDeclarations(values []Declaration, roles map[string]bool, project, unlinked bool) []Declaration {
	var output []Declaration
	for _, value := range values {
		role, known := roles[value.NodeID]
		if known && role == project || !known && unlinked {
			output = append(output, value)
		}
	}
	return output
}

func matchingRootDiagnostics(values []Diagnostic, rootIDs map[string]string, roles, consumed map[string]bool) []Diagnostic {
	for i := range values {
		for j := range values[i].Occurrences {
			occurrence := &values[i].Occurrences[j]
			if next := rootIDs[occurrence.ComponentRef]; next != "" && (roles[occurrence.NodeRef] || !consumed[occurrence.ComponentRef]) {
				occurrence.ComponentRef = next
			}
		}
	}
	return values
}
