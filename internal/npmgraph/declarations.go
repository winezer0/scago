package npmgraph

import (
	"fmt"
	"strings"

	packageurl "github.com/package-url/packageurl-go"
	"github.com/winezer0/scago/inventory"
)

func (b *builder) connect(owner work, req requirement) {
	d := b.declaration(owner, req)
	scope := d.Scope
	found := b.find(owner.entry, req.name)
	if found == nil || !found.valid {
		b.missing(owner, req, d)
		return
	}
	target := b.add(visit{key: found.key, scope: scope})
	c := b.components[target.ComponentID]
	d.NodeID, d.SubjectPURL = target.ID, c.PURL
	d.ID = inventory.DeclarationID(c.ID, d)
	c.Declarations = append(c.Declarations, d)
	relation := inventory.Dependency(owner.node.ID, target.ID)
	relation.DeclarationIDs = []string{d.ID}
	relation.Evidence = d.Evidence
	b.doc.Relations = append(b.doc.Relations, relation)
	if reason := requirementFailure(req, *c, owner.entry, found); reason != "" {
		o := inventory.DiagnosticOccurrence{NodeRef: target.ID, ComponentRef: target.ComponentID, DeclarationRef: d.ID, Scope: scope}
		diagnostic := b.issue(diagnosticRange, owner.entry.key, fmt.Sprintf("Requirement %q=%q is not verified by installed version %q (%s).", req.name, req.version, c.Version, reason), true, &o)
		diagnostic.Context = map[string]string{contextRequirementCheck: reason, contextRequirement: req.version, contextSelectedVersion: c.Version}
	}
}

func (b *builder) declaration(owner work, req requirement) inventory.Declaration {
	scope := owner.state.scope
	if req.kind == devDependencies {
		scope = inventory.ScopeDevelopment
	}
	d := inventory.Declaration{Version: req.version, DeclaredScope: req.kind, Scope: scope, EffectiveScope: scope, Optional: &req.optional, Evidence: b.evidence(owner.entry.canonical, req.name), Context: map[string]string{contextDeclaredName: req.name}}
	if req.optionalUnknown {
		d.Optional = nil
	}
	if b.legacy && owner.state.project {
		d.Evidence = b.legacyManifestEvidence(req.name)
	}
	return d
}

func (b *builder) missing(owner work, req requirement, d inventory.Declaration) {
	reason := reasonMissing
	if b.installed {
		reason = "npm_installed_not_observed"
	}
	d = b.unresolved(owner, req, d, reason)
	code := diagnosticMissing
	if req.optional {
		code = diagnosticOptional
	}
	o := inventory.DiagnosticOccurrence{DeclarationRef: d.ID, Scope: d.Scope}
	source := "lock"
	if b.installed {
		source = "observed"
	}
	b.issue(code, owner.entry.key, fmt.Sprintf("Dependency %q (%s) is absent from the %s installation map.", req.name, req.kind, source), !req.optional, &o)
}

func (b *builder) unresolved(owner work, req requirement, d inventory.Declaration, reason string) inventory.Declaration {
	d.NodeID, d.Disposition, d.Reason = owner.node.ID, inventory.DeclarationNotPropagated, reason
	name, _, alias := aliasTarget(req.version)
	if !alias {
		name = req.name
	}
	if validName(name) {
		parts := strings.SplitN(name, "/", 2)
		namespace := ""
		if len(parts) == 2 {
			namespace = parts[0]
		}
		d.SubjectPURL = packageurl.NewPackageURL(packageurl.TypeNPM, namespace, parts[len(parts)-1], "", nil, "").ToString()
	}
	d.ID = inventory.DeclarationID("", d)
	b.doc.Declarations = append(b.doc.Declarations, d)
	return d
}

func (b *builder) suppressed(owner work, meta metadata) {
	groups := []struct {
		kind   string
		values map[string]string
	}{{dependencies, meta.Dependencies}}
	if owner.state.project {
		groups = append(groups, struct {
			kind   string
			values map[string]string
		}{devDependencies, meta.DevDependencies})
	}
	for _, group := range groups {
		for _, name := range sortedKeys(group.values) {
			if _, exists := meta.OptionalDependencies[name]; !exists {
				continue
			}
			scope := owner.state.scope
			if group.kind == devDependencies {
				scope = inventory.ScopeDevelopment
			}
			d := inventory.Declaration{NodeID: owner.node.ID, Version: group.values[name], DeclaredScope: group.kind,
				Scope: scope, EffectiveScope: scope, Disposition: inventory.DeclarationNotPropagated,
				Reason: inventory.ReasonNPMOptionalPrecedence, Context: map[string]string{contextDeclaredName: name}, Evidence: b.evidence(owner.entry.canonical, name)}
			if b.legacy && owner.state.project {
				d.Evidence = b.legacyManifestEvidence(name)
			}
			b.doc.Declarations = append(b.doc.Declarations, d)
		}
	}
}
