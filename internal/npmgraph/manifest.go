package npmgraph

import (
	"reflect"

	"github.com/winezer0/scago/inventory"
)

type manifest struct {
	metadata metadata
	source   string
}

func (b *builder) compareManifest(owner work, input manifest) {
	e, m := owner.entry, input.metadata
	locked := b.entries[e.canonical].meta
	if m.Name != "" && m.Name != locked.Name || m.Version != "" && m.Version != locked.Version {
		o := inventory.DiagnosticOccurrence{NodeRef: owner.node.ID}
		b.issue(diagnosticManifest, e.key, "Manifest identity differs from the lock importer.", true, &o)
	}
	left, right := declaredRequirements(locked, true), declaredRequirements(m, true)
	if reflect.DeepEqual(left, right) {
		return
	}
	type key struct{ kind, name string }
	before, after := map[key]requirement{}, map[key]requirement{}
	for _, req := range left {
		before[key{req.kind, req.name}] = req
	}
	for _, req := range right {
		after[key{req.kind, req.name}] = req
	}
	var occurrences []inventory.DiagnosticOccurrence
	// Keep every original manifest declaration, including syntax shadowed by
	// optionalDependencies. Only changed declarations own a reconciliation gap.
	for _, req := range right {
		d := b.declaration(owner, req)
		d.Context[contextInstall] = e.key
		d.Evidence = []inventory.Reference{{Kind: inventory.EvidenceManifest, AnalyzerID: analyzer, OriginalName: req.name, Location: &inventory.Location{Path: input.source, LineBase: -1, ColumnBase: -1}}}
		d = b.unresolved(owner, req, d, reasonMismatch)
		if previous, ok := before[key{req.kind, req.name}]; !ok || previous != req {
			occurrences = append(occurrences, inventory.DiagnosticOccurrence{DeclarationRef: d.ID, Scope: d.Scope})
		}
	}
	// A removed manifest entry has no syntax to publish. Retain the lock's
	// observed declaration and the inspected manifest as comparison evidence.
	for _, req := range left {
		if _, ok := after[key{req.kind, req.name}]; ok {
			continue
		}
		d := b.declaration(owner, req)
		d.Evidence = append(d.Evidence, inventory.Reference{Kind: inventory.EvidenceManifest, AnalyzerID: analyzer, Location: &inventory.Location{Path: input.source, LineBase: -1, ColumnBase: -1}})
		d = b.unresolved(owner, req, d, reasonMismatch)
		occurrences = append(occurrences, inventory.DiagnosticOccurrence{DeclarationRef: d.ID, Scope: d.Scope})
	}
	b.doc.Diagnostics = append(b.doc.Diagnostics, inventory.Diagnostic{Code: diagnosticManifest, Message: "Manifest dependency declarations differ from the lock importer; locked facts are retained without resolving a new installation.", Ecosystem: ecosystem, Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete, AttributionComplete: true, Occurrences: occurrences, Evidence: b.evidence(e.key, "")})
}
