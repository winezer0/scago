package maven

import (
	"fmt"

	"github.com/winezer0/scago/inventory"
)

func artifactCoordinate(artifact Artifact) Coordinate {
	return Coordinate{GroupID: Field{Present: true, Value: artifact.Group}, ArtifactID: Field{Present: true, Value: artifact.Name}, Version: Field{Present: true, Value: artifact.Version}}
}

func graphComponent(node *graphNode, origin inventory.Origin, module string) inventory.Component {
	component := inventory.Component{Name: node.artifact.Name, Namespace: node.artifact.Group, Version: node.artifact.Version, Ecosystem: Ecosystem,
		Direct: node.direct, Scope: graphScope(node), BOMRef: module + "#" + graphReference(node)}
	component.PURL = artifactPURL(node.artifact)
	if component.Version != "" {
		component.VersionSource = inventory.VersionSourceResolved
	}
	if node.model != nil && node.model.reference != (inventory.Reference{}) {
		component.Evidence = []inventory.Reference{node.model.reference}
	}
	component.ID = inventory.ComponentID(component, origin)
	return component
}

func artifactPURL(artifact Artifact) string {
	if !concreteIdentity(artifact) {
		return ""
	}
	dep := Dependency{Coordinate: artifactCoordinate(artifact), Type: Field{Value: artifact.Type}, Classifier: Field{Value: artifact.Classifier}}
	if artifact.Type == typeJar {
		dep.Type.Value = ""
	}
	return purl(dep.Coordinate, artifact.Version, qualifiers(dep))
}

func appendGraph(document *inventory.Document, graph *dependencyGraph, options ResolveOptions) {
	if len(graph.nodes) == 0 {
		document.Diagnostics = append(document.Diagnostics, graph.diagnostics...)
		return
	}
	module := graph.root.model.filename
	scenario := ""
	// Scenario is supplied through the completed root context by the resolver;
	// graph identities remain isolated even if a conditional target selects the
	// same GAV as another target. A module never borrows another module's winner.
	if graph.root.model.scenario != "" {
		scenario = graph.root.model.scenario
	}
	nodes, components := map[*graphNode]inventory.Node{}, map[*graphNode]inventory.Component{}
	nodePositions := make(map[*graphNode]int, len(graph.nodes))
	entry := options.entry
	if entry == "" {
		entry = options.Path
	}
	owner := inventory.Graph{Origin: options.Origin, Entry: entry, Module: module, Scenario: scenario}
	owner.ID = inventory.GraphID(owner)
	document.Graphs = append(document.Graphs, owner)
	positions := map[string]int{}
	for _, node := range graph.nodes {
		component := graphComponent(node, options.Origin, module)
		instance := inventory.Occurrence(component, options.Origin, module+"#"+graphReference(node), entryContext(options, map[string]string{contextModule: module, contextScenario: scenario, contextScope: node.scope}))
		instance.Purpose = inventory.PurposeDependency
		instance.Project = node == graph.root
		if instance.Project {
			instance.Purpose = ""
		}
		instance.GraphID = owner.ID
		instance.Directness = inventory.DirectnessTransitive
		if node.direct {
			instance.Directness = inventory.DirectnessDirect
		}
		if instance.Project {
			instance.Directness = inventory.DirectnessUnknown
		}
		if instance.Project && graph.root.model.packaging != "" {
			instance.Context[contextPackaging] = graph.root.model.packaging
		}
		nodes[node], components[node] = instance, component
		nodePositions[node] = len(document.Nodes)
		document.Nodes = append(document.Nodes, instance)
	}
	for _, edge := range graph.edges {
		component := components[edge.to]
		instance := nodes[edge.to]
		declaration := inventory.Declaration{NodeID: instance.ID, Version: edge.declaration.rawVersion,
			DeclaredScope: edge.declaration.rawScope, EffectiveScope: edge.to.scope, Scope: graphScope(edge.to), Context: dependencyTypeContext(edge.declaration), Evidence: edge.declaration.dependencyEvidence()}
		if len(edge.declaration.relocations) > 0 {
			declaration.SubjectPURL = artifactPURL(edge.declaration.relocations[0].from)
		} else if edge.declaration.aliasFrom.valid() {
			declaration.SubjectPURL = artifactPURL(edge.declaration.aliasFrom)
		}
		if edge.declaration.value.Optional.Present {
			value := text(edge.declaration.value.Optional) == "true"
			declaration.Optional = &value
		}
		for _, exclusion := range edge.declaration.value.Exclusions {
			declaration.Exclusions = append(declaration.Exclusions, text(exclusion.GroupID)+":"+text(exclusion.ArtifactID))
		}
		declaration.ID = inventory.DeclarationID(component.ID, declaration)
		component.Declarations = append(component.Declarations, declaration)
		// An incoming declaration is native evidence for this dependency even
		// when its own descriptor could not be fetched. Never replace it with
		// a synthetic execution-only source.
		component.Evidence = appendReferences(component.Evidence, declaration.Evidence)
		if len(component.Declarations) == 1 {
			component.DeclaredVersion = declaration.Version
		} else if component.DeclaredVersion != declaration.Version {
			component.DeclaredVersion = ""
		}
		components[edge.to] = component
		relation := inventory.Dependency(nodes[edge.from].ID, instance.ID)
		relation.DeclarationIDs, relation.Evidence = []string{declaration.ID}, declaration.Evidence
		document.Relations = append(document.Relations, relation)
		appendRelocationDecisions(document, edge, declaration, component, entryContext(options, map[string]string{contextModule: module, contextScenario: scenario}))
		if component.Version != "" && (declaration.Version != component.Version || len(edge.declaration.management) > 0) {
			document.Decisions = append(document.Decisions, inventory.Decision{Kind: inventory.DecisionMediation, ValueKind: inventory.DecisionValueVersion, NodeID: instance.ID,
				DeclarationIDs: []string{declaration.ID}, Original: declaration.Version, Effective: component.Version,
				Context: entryContext(options, map[string]string{contextModule: module, contextScenario: scenario}), Evidence: append(append([]inventory.Reference(nil), declaration.Evidence...), edge.declaration.management...)})
		}
	}
	for _, node := range graph.nodes {
		component := components[node]
		document.Nodes[nodePositions[node]].Evidence = appendReferences(document.Nodes[nodePositions[node]].Evidence, component.Evidence)
		for _, declaration := range component.Declarations {
			if component.DeclaredVersion != declaration.Version {
				component.DeclaredVersion = ""
				break
			}
		}
		if node == graph.root {
			document.ProjectComponents = append(document.ProjectComponents, component)
		} else if index, exists := positions[component.ID]; exists {
			inventory.MergeComponentEvidence(&document.Components[index], component)
		} else {
			positions[component.ID] = len(document.Components)
			document.Components = append(document.Components, component)
		}
		for _, issue := range node.diagnostics {
			issue.ComponentRef = component.ID
			issue.AttributionComplete = true
			issue.Occurrences = []inventory.DiagnosticOccurrence{{ComponentRef: component.ID, NodeRef: nodes[node].ID, Module: module,
				Scope: graphScope(node), EffectiveScope: node.scope, Evidence: component.Evidence}}
			document.Diagnostics = append(document.Diagnostics, issue)
		}
	}
	for index, item := range graph.omitted {
		owner, ok := nodes[item.owner]
		if !ok {
			continue
		}
		dep := item.declaration
		artifact := dependencyArtifact(dep.value)
		subject := ""
		if concreteIdentity(artifact) {
			subject = purl(dep.value.Coordinate, "", qualifiers(artifactDefaults(dep.value)))
		}
		declaration := inventory.Declaration{NodeID: owner.ID, SubjectPURL: subject,
			OwnerPURL: components[item.owner].PURL, Version: dep.rawVersion, DeclaredScope: dep.rawScope,
			Disposition: inventory.DeclarationNotPropagated, Reason: item.reason, Evidence: dep.dependencyEvidence(),
			Context: entryContext(options, map[string]string{contextModule: module, contextScenario: scenario, "declaration": fmt.Sprint(index)})}
		if dep.value.Optional.Present && text(dep.value.Optional) != "" && !propertyPattern.MatchString(text(dep.value.Optional)) {
			value := text(dep.value.Optional) == "true"
			declaration.Optional = &value
		}
		for _, exclusion := range dep.value.Exclusions {
			declaration.Exclusions = append(declaration.Exclusions, text(exclusion.GroupID)+":"+text(exclusion.ArtifactID))
		}
		document.Declarations = append(document.Declarations, declaration)
	}
	document.Diagnostics = append(document.Diagnostics, graph.diagnostics...)
}

func appendRelocationDecisions(document *inventory.Document, edge graphEdge, declaration inventory.Declaration, component inventory.Component, context map[string]string) {
	if len(edge.declaration.relocations) == 0 && !edge.declaration.aliasFrom.valid() {
		return
	}
	appendStep := func(kind, from, to string, evidence []inventory.Reference) {
		document.Decisions = append(document.Decisions, inventory.Decision{Kind: kind, ValueKind: inventory.DecisionValuePackage,
			NodeID: declaration.NodeID, DeclarationIDs: []string{declaration.ID}, Original: from, Effective: to,
			Context: context, Evidence: append(append([]inventory.Reference(nil), declaration.Evidence...), evidence...)})
	}
	current := declaration.SubjectPURL
	for _, relocation := range edge.declaration.relocations {
		from, to := artifactPURL(relocation.from), artifactPURL(relocation.to)
		if current != from {
			appendStep(inventory.DecisionMediation, current, from, edge.declaration.management)
		}
		appendStep(inventory.DecisionReplacement, from, to, relocation.evidence)
		current = to
	}
	// Target management and nearest/first mediation can change versions between
	// redirects or after the last one. Record those links instead of asking the
	// shared inventory query to infer missing transformation steps.
	if component.PURL != "" && current != component.PURL {
		appendStep(inventory.DecisionMediation, current, component.PURL, edge.declaration.management)
	}
}

func entryContext(options ResolveOptions, values map[string]string) map[string]string {
	entry := options.entry
	if entry == "" {
		entry = options.Path
	}
	values[contextEntry] = entry
	return values
}
