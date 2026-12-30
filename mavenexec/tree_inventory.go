package mavenexec

import (
	"fmt"
	"maps"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/versionaudit"
)

const (
	treeNativeVersionOnly = "native_resolved_only"
	treeScopeTest         = "test"
	treeScopeCompile      = "compile"
	treeScopeRuntime      = "runtime"
	treeScopeProvided     = "provided"
	treeScopeSystem       = "system"
	treeEvidenceKind      = "maven_dependency_tree"
	treeEvidenceDirectory = "maven-command"
	treeSelectedEvidence  = "tree.json"
	treePathsEvidence     = "paths.json"
)

func (reader *treeReader) document() inventory.Document {
	document := inventory.Document{Origin: reader.options.Origin, Source: inventory.SourceGenerated}
	graphs := reader.graphs()
	nodes := map[int]inventory.Node{}
	identities := map[string]bool{}
	for index, record := range reader.records {
		component := reader.component(record)
		if !identities[component.ID] && len(identities) >= reader.options.Limits.Components {
			document.Diagnostics = append(document.Diagnostics, treeDiagnostic(treeLimited, treeLimitedText, reader.options.Entry))
			break
		}
		if record.parent >= 0 && len(document.Relations) >= reader.options.Limits.Edges {
			document.Diagnostics = append(document.Diagnostics, treeDiagnostic(treeLimited, treeLimitedText, reader.options.Entry))
			break
		}
		identities[component.ID] = true
		graph := graphs[record.tree]
		if record.parent == -1 {
			document.Graphs = append(document.Graphs, graph)
		}
		node := reader.occurrence(component, record, graph)
		nodes[index] = node
		document.Nodes = append(document.Nodes, node)
		if record.parent == -1 {
			document.ProjectComponents = append(document.ProjectComponents, component)
		} else {
			declaration := nativeDeclaration(component, node, record)
			component.Declarations = []inventory.Declaration{declaration}
			document.Components = append(document.Components, component)
			relation := inventory.Dependency(nodes[record.parent].ID, node.ID)
			relation.DeclarationIDs, relation.Evidence = []string{declaration.ID}, component.Evidence
			document.Relations = append(document.Relations, relation)
		}
		if !validTreeRecord(record) {
			diagnostic := treeDiagnostic(treeMalformed, treeMalformedText, reader.options.Entry)
			diagnostic.ComponentRef = component.ID
			diagnostic.AttributionComplete = true
			diagnostic.Occurrences = []inventory.DiagnosticOccurrence{{ComponentRef: component.ID, NodeRef: node.ID, EffectiveScope: record.scope, Scope: nativeScope(record.scope), Evidence: component.Evidence}}
			document.Diagnostics = append(document.Diagnostics, diagnostic)
		}
	}
	return document
}

func (reader *treeReader) graphs() []inventory.Graph {
	graphs := make([]inventory.Graph, reader.trees)
	for i := range graphs {
		graph := inventory.Graph{Origin: reader.options.Origin, Entry: reader.options.Entry, Module: reader.options.Module, OriginalRef: fmt.Sprintf(treeReference, i)}
		graph.ID = inventory.GraphID(graph)
		graphs[i] = graph
	}
	return graphs
}

func (reader *treeReader) component(record treeRecord) inventory.Component {
	artifact := record.artifact
	if !versionaudit.IsConcreteVersion(maven.Ecosystem, artifact.Version) {
		artifact.Version = ""
	}
	component := inventory.Component{Name: artifact.Name, Namespace: artifact.Group, Version: artifact.Version, Ecosystem: maven.Ecosystem,
		PURL: artifact.PURL(), BOMRef: record.reference, Scope: nativeScope(record.scope), Direct: record.depth == 1}
	if component.Version != "" {
		component.VersionSource = inventory.VersionSourceResolved
	}
	component.Evidence = []inventory.Reference{{Kind: treeEvidenceKind, AnalyzerID: reader.options.Origin.AnalyzerID, RunID: reader.options.Origin.RunID, NodeID: record.reference, VersionReason: treeNativeVersionOnly, OriginalName: record.artifact.Group + ":" + record.artifact.Name + ":" + record.artifact.Version}}
	if reader.options.EvidencePath != "" {
		component.Evidence[0].Location = &inventory.Location{Path: reader.options.EvidencePath, Snapshot: reader.options.EvidenceSHA256, LineBase: -1, ColumnBase: -1}
	}
	component.ID = inventory.ComponentID(component, reader.options.Origin)
	return component
}

func (reader *treeReader) occurrence(component inventory.Component, record treeRecord, graph inventory.Graph) inventory.Node {
	context := map[string]string{}
	if reader.options.Entry != "" {
		context[inventory.ContextEntry] = reader.options.Entry
	}
	if reader.options.Module != "" {
		context[inventory.ContextModule] = reader.options.Module
	}
	node := inventory.Occurrence(component, reader.options.Origin, record.reference, context)
	node.GraphID = graph.ID
	node.Project = record.parent == -1
	node.Directness = inventory.DirectnessTransitive
	node.Purpose = inventory.PurposeDependency
	if record.depth == 1 {
		node.Directness = inventory.DirectnessDirect
	}
	if node.Project {
		node.Directness, node.Purpose = inventory.DirectnessUnknown, ""
	}
	return node
}

func nativeDeclaration(component inventory.Component, node inventory.Node, record treeRecord) inventory.Declaration {
	// The tree reports selected versions/effective scopes, not original POM
	// expressions, exclusions or declaration scope. Do not fabricate those facts.
	// Its optional flag can be inherited along the native dependency path; retain
	// the reported value without claiming an explicit <optional> source element.
	declaration := inventory.Declaration{NodeID: node.ID, EffectiveScope: record.scope, Scope: nativeScope(record.scope), Optional: record.optional, Context: maps.Clone(node.Context), Evidence: component.Evidence}
	declaration.ID = inventory.DeclarationID(component.ID, declaration)
	return declaration
}

func nativeScope(scope string) string {
	if scope == treeScopeTest {
		return inventory.ScopeDevelopment
	}
	return ""
}

func validTreeRecord(record treeRecord) bool {
	artifact := record.artifact
	if record.invalid || artifact.PURL() == "" || artifact.Version == "" || artifact.Type == "" || !versionaudit.IsConcreteVersion(maven.Ecosystem, artifact.Version) {
		return false
	}
	if strings.ContainsAny(artifact.Group+artifact.Name+artifact.Type+artifact.Classifier, " \t\r\n${}") {
		return false
	}
	if record.parent == -1 {
		return true
	}
	if record.optional == nil {
		return false
	}
	switch record.scope {
	case treeScopeCompile, treeScopeRuntime, treeScopeProvided, treeScopeSystem, treeScopeTest:
		return true
	default:
		return false
	}
}
