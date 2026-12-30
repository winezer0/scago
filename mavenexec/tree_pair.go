package mavenexec

import (
	"maps"
	"slices"
	"strconv"

	packageurl "github.com/package-url/packageurl-go"
	"github.com/winezer0/scago/inventory"
)

const (
	nativePathsCode = "mvn_command_paths_unverified"
	nativePathsText = "Detailed native paths could not be reconciled with selected dependencies; selected candidates, effective scopes and directness were retained without asserting transitive paths."
	nativeDAGRef    = "native-dag:"
	nativeUnknown   = "unknown"
)

type nativeOccurrenceKey struct {
	graph, component, scope, optional string
	project                           bool
}

// Selection establishes versions and aggregate effective scopes. Only detailed
// paths below selected ancestors establish relationships. The selected display
// tree alone is unsafe for scope projection after Maven promotes a shared scope.
func reconcileNativeTrees(selected, detailed inventory.Document) inventory.Document {
	selected, detailed = inventory.Normalize(selected), inventory.Normalize(detailed)
	if !compatibleNativeTrees(selected, detailed) {
		selected.Diagnostics = append(selected.Diagnostics, detailed.Diagnostics...)
		return unlocatedNativeSelection(selected)
	}
	merged := nativePathDAG(selected, detailed)
	for _, scope := range []inventory.Scope{{}, {ExcludeDev: true}, {DirectOnly: true}, {ExcludeDev: true, DirectOnly: true}} {
		if !sameNativeCandidates(selected, merged, scope) {
			return unlocatedNativeSelection(selected)
		}
	}
	return merged
}

func compatibleNativeTrees(selected, detailed inventory.Document) bool {
	if len(selected.Graphs) != 1 || len(detailed.Graphs) != 1 || len(selected.ProjectComponents) != 1 || len(detailed.ProjectComponents) != 1 {
		return false
	}
	if selected.Graphs[0].ID != detailed.Graphs[0].ID || selected.ProjectComponents[0].ID != detailed.ProjectComponents[0].ID {
		return false
	}
	for _, document := range []inventory.Document{selected, detailed} {
		if slices.ContainsFunc(document.Diagnostics, func(issue inventory.Diagnostic) bool { return issue.Incomplete() }) {
			return false
		}
	}
	return true
}

func unlocatedNativeSelection(selected inventory.Document) inventory.Document {
	projects := map[string]bool{}
	for _, node := range selected.Nodes {
		projects[node.ID] = node.Project
	}
	// Preserve proven direct project edges. Other selected nodes remain explicit
	// unlocated observations: missing detailed paths must not erase known runtime
	// candidates during the shared, analyzer-independent scope projection.
	selected.Relations = slices.DeleteFunc(slices.Clone(selected.Relations), func(edge inventory.Relation) bool { return !projects[edge.From] })
	selected.Edges = nil
	entry := ""
	if len(selected.Graphs) > 0 {
		entry = selected.Graphs[0].Entry
	}
	selected.Diagnostics = append(selected.Diagnostics, treeDiagnostic(nativePathsCode, nativePathsText, entry))
	return selected
}

func sameNativeCandidates(selected, merged inventory.Document, scope inventory.Scope) bool {
	left, err := inventory.NewResult(unlocatedNativeSelection(selected), inventory.Execution{Status: inventory.StatusComplete})
	if err != nil {
		return false
	}
	right, err := inventory.NewResult(merged, inventory.Execution{Status: inventory.StatusComplete})
	if err != nil {
		return false
	}
	left, err = left.ForScope(scope)
	if err != nil {
		return false
	}
	right, err = right.ForScope(scope)
	if err != nil {
		return false
	}
	want := map[string]bool{}
	for _, component := range inventory.ForMatching(left.Document).Components {
		want[component.ID] = true
	}
	for _, component := range inventory.ForMatching(right.Document).Components {
		if !want[component.ID] {
			return false
		}
		delete(want, component.ID)
	}
	return len(want) == 0
}

type nativeDAGBuilder struct {
	document       inventory.Document
	components     map[string]inventory.Component
	declarations   map[string]inventory.Declaration
	nodes          map[string]inventory.Node
	canonical      map[nativeOccurrenceKey]int
	nodeIDs        map[string]string
	declarationIDs map[string]string
	selections     map[string]string
	observed       map[string]inventory.Component
	scopes         map[string]nativeScopeSelection
}

func nativePathDAG(selected, detailed inventory.Document) inventory.Document {
	scopes, valid := selectedNativeScopes(selected)
	if !valid {
		return unlocatedNativeSelection(selected)
	}
	builder := nativeDAGBuilder{document: inventory.Document{Origin: selected.Origin, Source: selected.Source, Graphs: selected.Graphs, ProjectComponents: selected.ProjectComponents},
		components: map[string]inventory.Component{}, declarations: map[string]inventory.Declaration{}, nodes: map[string]inventory.Node{}, canonical: map[nativeOccurrenceKey]int{}, nodeIDs: map[string]string{}, declarationIDs: map[string]string{},
		selections: nativeVersionSelections(selected, detailed), observed: map[string]inventory.Component{}, scopes: scopes}
	for _, component := range append(slices.Clone(selected.Components), selected.ProjectComponents...) {
		component.Declarations = nil
		builder.components[component.ID] = component
	}
	for _, component := range detailed.Components {
		builder.observed[component.ID] = component
		for _, declaration := range component.Declarations {
			builder.declarations[declaration.NodeID] = declaration
		}
	}
	for _, node := range detailed.Nodes {
		builder.nodes[node.ID] = node
	}
	paths, verified := selectedNativePaths(detailed, builder.selections)
	if !verified {
		return unlocatedNativeSelection(selected)
	}
	for _, id := range paths {
		if !builder.addNode(builder.nodes[id]) {
			return unlocatedNativeSelection(selected)
		}
	}
	for _, relation := range detailed.Relations {
		builder.addRelation(relation)
	}
	for _, component := range selected.Components {
		builder.document.Components = append(builder.document.Components, builder.components[component.ID])
	}
	return inventory.Normalize(builder.document)
}

func selectedNativePaths(detailed inventory.Document, selections map[string]string) ([]string, bool) {
	children, nodes := map[string][]string{}, map[string]inventory.Node{}
	var pending, retained []string
	for _, node := range detailed.Nodes {
		nodes[node.ID] = node
		if node.Project {
			pending = append(pending, node.ID)
		}
	}
	for _, relation := range detailed.Relations {
		children[relation.From] = append(children[relation.From], relation.To)
	}
	seen := map[string]bool{}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		selectedVersion := selections[nodes[id].ComponentID]
		if selectedVersion == "" {
			return nil, false
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		retained = append(retained, id)
		// A conflict loser proves an incoming route to the selected version,
		// never the loser's children. Selected occurrences supply its outgoing DAG.
		if selectedVersion == nodes[id].ComponentID {
			pending = append(pending, children[id]...)
		}
	}
	return retained, true
}

func (builder *nativeDAGBuilder) addNode(observed inventory.Node) bool {
	declaration := builder.declarations[observed.ID]
	originalComponent := observed.ComponentID
	observed.ComponentID = builder.selections[originalComponent]
	if originalComponent != observed.ComponentID {
		declaration.SubjectPURL = builder.observed[originalComponent].PURL
	}
	if !observed.Project {
		effective, evidence, verified := builder.scopes[observed.ComponentID].forPath(declaration.EffectiveScope)
		if !verified {
			return false
		}
		// Audit eligibility is the intersection of the selected artifact scope
		// and the observed path scope. A loser compile route cannot promote a
		// selected test dependency; a test-only route cannot promote a winner.
		declaration.EffectiveScope, declaration.Scope = effective, nativeScope(effective)
		declaration.Evidence = append(slices.Clone(declaration.Evidence), evidence...)
		observed.Evidence = append(slices.Clone(observed.Evidence), evidence...)
	}
	optional := nativeUnknown
	if declaration.Optional != nil {
		optional = strconv.FormatBool(*declaration.Optional)
	}
	key := nativeOccurrenceKey{observed.GraphID, observed.ComponentID, declaration.EffectiveScope, optional, observed.Project}
	index, exists := builder.canonical[key]
	if !exists {
		component := builder.components[observed.ComponentID]
		reference := nativeDAGRef + nativeDigest([]byte(key.graph+"\x00"+key.component+"\x00"+key.scope+"\x00"+key.optional+"\x00"+strconv.FormatBool(key.project)))
		node := inventory.Occurrence(component, builder.document.Origin, reference, maps.Clone(observed.Context))
		node.GraphID, node.Project, node.Purpose, node.Directness = observed.GraphID, observed.Project, observed.Purpose, observed.Directness
		index = len(builder.document.Nodes)
		builder.canonical[key] = index
		builder.document.Nodes = append(builder.document.Nodes, node)
	}
	node := &builder.document.Nodes[index]
	node.Evidence = append(node.Evidence, observed.Evidence...)
	if observed.Directness == inventory.DirectnessDirect {
		node.Directness = inventory.DirectnessDirect
	}
	builder.nodeIDs[observed.ID] = node.ID
	if observed.Project {
		return true
	}
	component := builder.components[observed.ComponentID]
	declaration.NodeID = node.ID
	declaration.ID = inventory.DeclarationID(component.ID, declaration)
	component.Declarations = append(component.Declarations, declaration)
	component.Evidence = append(component.Evidence, observed.Evidence...)
	builder.components[component.ID] = component
	builder.declarationIDs[builder.declarations[observed.ID].ID] = declaration.ID
	if originalComponent != observed.ComponentID {
		builder.document.Decisions = append(builder.document.Decisions, inventory.Decision{Kind: inventory.DecisionMediation, ValueKind: inventory.DecisionValuePackage,
			NodeID: node.ID, DeclarationIDs: []string{declaration.ID}, Original: declaration.SubjectPURL, Effective: component.PURL,
			Context: maps.Clone(observed.Context), Evidence: append(slices.Clone(component.Evidence), observed.Evidence...)})
	}
	return true
}

type nativeScopeSelection struct {
	values map[string][]inventory.Reference
}

// Scope comes from the selected tree, keyed by full physical identity, including
// classifier/type. Multiple selected path scopes remain independent facts.
func selectedNativeScopes(selected inventory.Document) (map[string]nativeScopeSelection, bool) {
	scopes := map[string]nativeScopeSelection{}
	for _, component := range append(slices.Clone(selected.Components), selected.ProjectComponents...) {
		for _, declaration := range component.Declarations {
			if declaration.EffectiveScope == "" {
				continue
			}
			previous := scopes[component.ID]
			if previous.values == nil {
				previous.values = map[string][]inventory.Reference{}
			}
			previous.values[declaration.EffectiveScope] = append(previous.values[declaration.EffectiveScope], declaration.Evidence...)
			scopes[component.ID] = previous
		}
	}
	for _, node := range selected.Nodes {
		if !node.Project && len(scopes[node.ComponentID].values) == 0 {
			return nil, false
		}
	}
	return scopes, true
}

func (selection nativeScopeSelection) forPath(scope string) (string, []inventory.Reference, bool) {
	if evidence, exists := selection.values[scope]; exists {
		return scope, evidence, true
	}
	if len(selection.values) != 1 {
		return "", nil, false
	}
	for effective, evidence := range selection.values {
		if nativeScope(scope) == inventory.ScopeDevelopment {
			effective = treeScopeTest
		}
		return effective, evidence, true
	}
	return "", nil, false
}

// The native JSON already uses physical artifact extensions. Removing only the
// version preserves classifier/type qualifiers, unlike a group/artifact join.
func nativeVariant(component inventory.Component) string {
	value, err := packageurl.FromString(component.PURL)
	if err != nil {
		return ""
	}
	value.Version = ""
	return value.ToString()
}

func nativeVersionSelections(selected, detailed inventory.Document) map[string]string {
	winners, selections := map[string]string{}, map[string]string{}
	for _, component := range selected.Components {
		key := nativeVariant(component)
		if previous, exists := winners[key]; exists && previous != component.ID {
			winners[key] = ""
			continue
		}
		winners[key] = component.ID
	}
	for _, component := range detailed.Components {
		selections[component.ID] = winners[nativeVariant(component)]
	}
	for _, component := range selected.ProjectComponents {
		selections[component.ID] = component.ID
	}
	return selections
}

func (builder *nativeDAGBuilder) addRelation(observed inventory.Relation) {
	from, to := builder.nodeIDs[observed.From], builder.nodeIDs[observed.To]
	if from == "" || to == "" {
		return
	}
	relation := inventory.Dependency(from, to)
	relation.Evidence = observed.Evidence
	for _, id := range observed.DeclarationIDs {
		if rewritten := builder.declarationIDs[id]; rewritten != "" {
			relation.DeclarationIDs = append(relation.DeclarationIDs, rewritten)
		}
	}
	builder.document.Relations = append(builder.document.Relations, relation)
}
