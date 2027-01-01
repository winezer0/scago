package npmgraph

import "github.com/winezer0/scago/inventory"

func (b *builder) observeOccurrence(state visit, node inventory.Node, c inventory.Component, e *entry) {
	o := inventory.DiagnosticOccurrence{NodeRef: node.ID, ComponentRef: c.ID, Scope: state.scope}
	if b.legacy && !state.project {
		b.issue(diagnosticLegacyMetadata, e.key, "v1 requires does not establish peer/optional declaration completeness; installed facts are retained.", true, &o)
	}
	if c.PURL == "" && (!b.projectEntry(e.key) || e.meta.Name != "") || c.Version == "" && !b.projectEntry(e.key) {
		record := "Lock record"
		if b.installed {
			record = "Installed manifest"
		}
		b.issue(diagnosticIdentity, e.key, record+" lacks a concrete npm identity; source expressions are not used as versions.", true, &o)
	}
	meta := b.entries[e.canonical].meta
	if meta.InBundle || bundleDeclared(meta.Bundle) || bundleDeclared(meta.Bundled) {
		record := "lock record"
		if b.installed {
			record = "installed manifest"
		}
		b.issue(diagnosticUnsupported, e.key, "Bundled dependency closure is not established by this "+record+".", true, &o)
	}
}
