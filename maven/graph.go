package maven

import (
	"fmt"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

type graphNode struct {
	artifact    Artifact
	model       *effectiveModel
	parent      *graphNode
	depth       int
	scope       string
	direct      bool
	exclusions  []Coordinate
	diagnostics []inventory.Diagnostic
}

type graphEdge struct {
	from, to    *graphNode
	declaration modelDependency
	scope       string
}

type omittedDeclaration struct {
	owner       *graphNode
	declaration modelDependency
	reason      string
}

type dependencyGraph struct {
	context           *moduleContext
	selectionComplete bool
	allocation        *graphAllocation
	root              *graphNode
	nodes             []*graphNode
	edges             []graphEdge
	omitted           []omittedDeclaration
	requests          map[string][]versionRequirement
	candidates        []aliasCandidate
	diagnostics       []inventory.Diagnostic
}

func (r *resolution) buildGraph(module *moduleContext, selection graphSelection) *dependencyGraph {
	model := module.model
	root := &graphNode{artifact: model.artifact, model: model, scope: scopeCompile, diagnostics: model.diagnostics}
	root.diagnostics = append(append([]inventory.Diagnostic(nil), root.diagnostics...), module.diagnostics...)
	if !module.supportedPackaging() {
		root.diagnostics = append(root.diagnostics, diagnostic(diagnosticUnknownPackaging, unknownPackagingMessage, model.filename))
	}
	if !model.artifact.valid() {
		root.diagnostics = append(root.diagnostics, diagnostic(diagnosticUnknownCoordinate, unknownCoordinateMessage, model.reference.Location.Path))
	}
	graph := &dependencyGraph{context: module, root: root, allocation: r.sources.budget.graph(), requests: map[string][]versionRequirement{}}
	graph.selectionComplete = module.selectionComplete
	if !graph.allocation.node(graphComponent(root, r.options.Origin, model.filename).ID, false) {
		graph.diagnostics = append(graph.diagnostics, budgetDiagnostic(model.filename))
		return graph
	}
	graph.nodes = []*graphNode{root}
	collection := graphCollection{r: r, graph: graph, selection: selection, versions: map[string]string{}, winners: map[string]*graphNode{}}
	for index := 0; index < len(graph.nodes) && r.ctx.Err() == nil; index++ {
		owner := graph.nodes[index]
		if owner.model != nil && !collection.collectOwner(owner) {
			return graph.limited(collection.winners)
		}
	}
	graph.finalize(collection.winners)
	return graph
}

type graphCollection struct {
	r         *resolution
	graph     *dependencyGraph
	selection graphSelection
	versions  map[string]string
	winners   map[string]*graphNode
}

func (c *graphCollection) collectOwner(owner *graphNode) bool {
	r, graph, model := c.r, c.graph, c.graph.context
	for _, declaration := range owner.model.dependencies {
		dep, reason := prepareDependency(model, owner, declaration)
		if reason != "" {
			if !graph.allocation.edge() {
				return false
			}
			graph.omitted = append(graph.omitted, omittedDeclaration{owner, dep, reason})
			continue
		}
		if r.osSession != nil {
			owner.diagnostics = append(owner.diagnostics, r.osSession.dependencyDiagnostics(dep)...)
		}
		if owner.depth >= r.options.MaxGraphDepth {
			owner.diagnostics = append(owner.diagnostics, budgetDiagnostic(owner.artifact.gav()))
			return true
		}
		if !c.collectDependency(owner, dep) {
			return false
		}
	}
	return true
}

func (c *graphCollection) collectDependency(owner *graphNode, dep modelDependency) bool {
	r, graph, model, root := c.r, c.graph, c.graph.context, c.graph.root
	forced, versions, winners := c.selection.versions, c.versions, c.winners
	dep, descriptor := r.canonicalDependency(model, owner, dep, forced)
	if excluded(owner.exclusions, dependencyArtifact(dep.value)) {
		if !graph.allocation.edge() {
			return false
		}
		graph.omitted = append(graph.omitted, omittedDeclaration{owner, dep, reasonExcluded})
		return true
	}
	key := dependencyKey(dep.value)
	requested := dependencyArtifact(dep.value)
	graph.requests[key] = append(graph.requests[key], versionRequirement{version: requested.Version, artifact: requested, repositories: owner.model.repositories})
	selected, ok := forced[key]
	if !ok {
		selected, ok = versions[key]
	}
	if !ok {
		selected = requested.Version
		versions[key] = selected
	}
	artifact := requested
	artifact.Version = selected
	if alias, exists := c.selection.aliases[key]; exists {
		artifact = alias
		key = artifactKey(alias)
		if artifactKey(descriptor.artifact) != key {
			dep.aliasFrom = descriptor.artifact
		}
	}
	if !artifact.valid() {
		artifact.Version = ""
	}
	if cyclicAncestor(owner, artifact) {
		if !graph.allocation.edge() {
			return false
		}
		owner.diagnostics = append(owner.diagnostics, diagnostic(diagnosticDependencyCycle, dependencyCycleMessage, requested.gav()))
		graph.omitted = append(graph.omitted, omittedDeclaration{owner, dep, reasonDependencyCycle})
		return true
	}
	if target := winners[key]; target != nil && target.artifact.Version == artifact.Version {
		graph.retainDescriptorGaps(descriptor, dep.reference)
		if graph.reaches(target, owner) {
			if selectedAncestor(target, owner) {
				owner.diagnostics = append(owner.diagnostics, diagnostic(diagnosticDependencyCycle, dependencyCycleMessage, requested.gav()))
			}
			return true
		}
		if !graph.allocation.edge() {
			return false
		}
		graph.appendDependencyEdge(owner, target, dep, descriptor.artifact)
		return true
	}
	target := &graphNode{artifact: artifact, parent: owner, depth: owner.depth + 1, direct: owner == root, scope: text(dep.value.Scope), exclusions: append(append([]Coordinate(nil), owner.exclusions...), dep.value.Exclusions...)}
	if !graph.allocation.node(graphComponent(target, r.options.Origin, model.model.filename).ID, true) {
		return false
	}
	graph.nodes = append(graph.nodes, target)
	graph.appendDependencyEdge(owner, target, dep, descriptor.artifact)
	eligible := selected == requested.Version || mavenversion.IsHardRequirement(requested.Version)
	if _, aliased := c.selection.aliases[dependencyKey(dep.value)]; aliased {
		eligible = descriptor.artifact == artifact
	}
	if artifact.Version == "" {
		// A contradictory group still owns one selected, unresolved occurrence.
		// All incoming declarations/constraints must share it without expanding
		// an arbitrary descriptor or publishing duplicate occurrence identities.
		if concreteIdentity(artifact) {
			winners[key] = target
		}
		target.diagnostics = append(target.diagnostics, diagnostic(diagnosticUnknownCoordinate, unknownCoordinateMessage, requested.gav()))
		return true
	}
	if !eligible {
		graph.retainDescriptorGaps(descriptor, dep.reference)
		return true
	}
	winners[key] = target
	if target.scope == scopeSystem {
		return true
	}
	if descriptor.artifact.gav() != artifact.gav() && descriptor.model != nil {
		descriptor = r.describe(artifact, owner.model.repositories, nil)
	}
	if descriptor.model != nil && descriptor.model.descriptorOnly {
		var issues []inventory.Diagnostic
		descriptor.model, issues = r.load(artifact, owner.model.repositories)
		descriptor.diagnostics = append(descriptor.diagnostics, issues...)
	}
	target.model, target.diagnostics = descriptor.model, descriptor.diagnostics
	if target.model != nil {
		target.diagnostics = append(target.diagnostics, target.model.diagnostics...)
		target.diagnostics = append(target.diagnostics, target.model.extensionDiagnostics(false)...)
	}
	return true
}

func (g *dependencyGraph) appendDependencyEdge(owner, target *graphNode, dep modelDependency, artifact Artifact) {
	g.edges = append(g.edges, graphEdge{owner, target, dep, text(dep.value.Scope)})
	g.candidates = append(g.candidates, aliasCandidate{owner, artifact, dep})
}

// An unread descriptor may itself redirect to another identity. An existing
// conflict winner cannot prove that the unread declaration is merely an alias.
// Keep this uncertainty unscoped rather than attaching it to the winner's GAV.
func (g *dependencyGraph) retainDescriptorGaps(descriptor dependencyDescriptor, reference inventory.Reference) {
	if descriptor.model != nil {
		return
	}
	for _, issue := range descriptor.diagnostics {
		if issue.Incomplete() {
			issue.Evidence = append(issue.Evidence, reference)
			g.diagnostics = append(g.diagnostics, issue)
		}
	}
}

func (g *dependencyGraph) limited(winners map[string]*graphNode) *dependencyGraph {
	g.diagnostics = append(g.diagnostics, budgetDiagnostic(g.root.model.filename))
	g.finalize(winners)
	return g
}

func prepareDependency(root *moduleContext, owner *graphNode, declaration modelDependency) (modelDependency, string) {
	if owner.depth > 0 && !owner.model.sessionPrepared {
		var reason string
		declaration, reason = owner.model.preparePropagation(declaration)
		if reason != "" {
			return declaration, reason
		}
	}
	dep := owner.model.expandDependency(declaration)
	if !owner.model.sessionPrepared {
		dep = owner.model.injectManagement(dep)
	}
	if owner.depth > 0 {
		if reason := transitiveReason(dep.value); reason != "" {
			return dep, reason
		}
		variant, _ := root.artifactDependency(dep.value)
		root.demandGraphManagement(variant)
		if management, ok := root.lookupGraphManagement(variant); ok {
			management = management.resolveManagedVersion()
			if text(management.value.Version) != "" && text(management.value.Version) != text(dep.value.Version) {
				dep.management = append(dep.management, management.reference)
				dep.management = append(dep.management, management.management...)
			}
			dep = mergeDependency(dep, management, true)
		}
	}
	dep.value, dep.typeEvidence = root.artifactDependency(dep.value)
	if excluded(owner.exclusions, dependencyArtifact(dep.value)) {
		return dep, reasonExcluded
	}
	dep.resolvedScope = text(dep.value.Scope)
	if owner.depth == 0 {
		dep.value.Scope.Value = effectiveScope(dep.resolvedScope)
	} else {
		dep.value.Scope.Value = deriveScope(owner.scope, dep.resolvedScope)
	}
	return dep, ""
}

func (m *effectiveModel) injectManagement(dep modelDependency) modelDependency {
	m.demandManagement(dep.value, false)
	if management, ok := m.lookupManagement(dep.value); ok {
		hadVersion := text(dep.value.Version) != ""
		dep = mergeDependency(dep, management, false).resolveManagedVersion()
		if !hadVersion && text(dep.value.Version) != "" {
			dep.management = append(dep.management, management.reference)
		}
	}
	return dep
}

func selectedAncestor(target, parent *graphNode) bool {
	for node := parent; node != nil; node = node.parent {
		if target == node {
			return true
		}
	}
	return false
}

func cyclicAncestor(owner *graphNode, artifact Artifact) bool {
	variant := func(value Artifact) string {
		return dependencyKey(Dependency{Coordinate: artifactCoordinate(value), Type: Field{Value: value.Type}, Classifier: Field{Value: value.Classifier}})
	}
	for ancestor := owner; ancestor != nil; ancestor = ancestor.parent {
		if artifact.Version != "" && ancestor.artifact.gav() == artifact.gav() && variant(ancestor.artifact) == variant(artifact) {
			return true
		}
	}
	return false
}

func (g *dependencyGraph) reaches(start, target *graphNode) bool {
	queue, seen := []*graphNode{start}, map[*graphNode]bool{}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if node == target {
			return true
		}
		if seen[node] {
			continue
		}
		seen[node] = true
		for _, edge := range g.edges {
			if edge.from == node {
				queue = append(queue, edge.to)
			}
		}
	}
	return false
}

func (g *dependencyGraph) finalize(winners map[string]*graphNode) {
	incoming := g.edges
	g.edges = nil
	for _, edge := range incoming {
		if winner := winners[artifactKey(edge.to.artifact)]; winner != nil && winner.artifact.Version == edge.to.artifact.Version {
			edge.to = winner
		}
		if !g.reaches(edge.to, edge.from) {
			g.edges = append(g.edges, edge)
		}
	}
	// Only the eligible nearest/first occurrence supplies descendants. Aliased
	// incoming declarations retain their original scope and exclusion evidence.
	reachable := map[*graphNode]bool{g.root: true}
	queue := []*graphNode{g.root}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		for _, edge := range g.edges {
			if edge.from == node && !reachable[edge.to] {
				reachable[edge.to] = true
				queue = append(queue, edge.to)
			}
		}
	}
	var nodes []*graphNode
	for _, node := range g.nodes {
		if reachable[node] {
			nodes = append(nodes, node)
		}
	}
	g.nodes = nodes
	var edges []graphEdge
	for _, edge := range g.edges {
		if reachable[edge.from] && reachable[edge.to] {
			edges = append(edges, edge)
		}
	}
	g.edges = edges
	g.finalizeScopes()
}

func (g *dependencyGraph) finalizeScopes() {
	scopes, direct := map[*graphNode]string{g.root: scopeCompile}, map[*graphNode]bool{}
	var queue []*graphNode
	for _, edge := range g.edges {
		// Maven's JavaScopeSelector keeps the first direct declaration's scope
		// even when a later relocation alias supplies the winning version.
		if edge.from == g.root && !direct[edge.to] {
			scopes[edge.to], direct[edge.to] = edge.scope, true
			queue = append(queue, edge.to)
		}
	}
	for len(queue) > 0 {
		owner := queue[0]
		queue = queue[1:]
		for _, edge := range g.edges {
			if edge.from != owner || direct[edge.to] {
				continue
			}
			scope := deriveScope(scopes[owner], edge.declaration.resolvedScope)
			if scopeRank(scope) > scopeRank(scopes[edge.to]) {
				scopes[edge.to] = scope
				queue = append(queue, edge.to)
			}
		}
	}
	for _, node := range g.nodes {
		if node != g.root {
			node.scope, node.direct = scopes[node], direct[node]
		}
	}
}

func graphReference(node *graphNode) string {
	return fmt.Sprintf("%s:%s:%s:%s:%s", node.artifact.Group, node.artifact.Name, node.artifact.Version, node.artifact.Type, node.artifact.Classifier)
}

func graphScope(node *graphNode) string {
	if node.scope == scopeTest {
		return inventory.ScopeDevelopment
	}
	return ""
}

func concreteIdentity(artifact Artifact) bool {
	return literal(artifact.Group) && literal(artifact.Name) && !strings.ContainsAny(artifact.Group+artifact.Name, "/\\:$?#%")
}
