package npmgraph

import (
	"context"
	"fmt"
	"path"
	"strings"

	packageurl "github.com/package-url/packageurl-go"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmsource"
)

type visit struct {
	key, scope string
	project    bool
}
type work struct {
	state visit
	node  inventory.Node
	entry *entry
}

type builder struct {
	installed                 bool
	rootKey                   string
	legacy                    bool
	ctx                       context.Context
	options                   Options
	doc                       inventory.Document
	entries                   map[string]*entry
	components                map[string]*inventory.Component
	manifests                 map[string]manifest
	projects                  map[string]bool
	nodes                     map[visit]inventory.Node
	touched                   map[string]bool
	queue                     []work
	position, next, relations int
}

func newBuilder(ctx context.Context, options Options) *builder {
	return &builder{ctx: ctx, options: options, doc: inventory.Document{Source: inventory.SourceGenerated}, entries: map[string]*entry{}, components: map[string]*inventory.Component{}, manifests: map[string]manifest{}, projects: map[string]bool{}, nodes: map[visit]inventory.Node{}, touched: map[string]bool{}}
}

func (b *builder) component(e *entry) *inventory.Component {
	meta := b.entries[e.canonical].meta
	name, version := meta.Name, meta.Version
	if name == "" {
		name = installedName(e.key)
	}
	knownName := name != ""
	if b.installed && meta.Name == "" {
		knownName = false
	}
	if name == "" && isImporter(e.key) {
		name = path.Base(e.key)
		if name == "." || name == "" {
			name = rootLabel
		}
	}
	aliasName, aliasVersion, alias := aliasTarget(version)
	if alias && !b.installed {
		name, version = aliasName, aliasVersion
		knownName = true
	}
	if b.entries[e.canonical].aliasConflict {
		knownName = false
		version = ""
	}
	c := inventory.Component{Name: name, Version: version, Ecosystem: ecosystem, BOMRef: b.options.Path + ":" + e.key, VersionSource: b.versionSource(), SourceEngines: []string{b.engine()}, Evidence: b.evidence(e.key, "")}
	if knownName && validName(name) {
		concrete := npmsource.ValidIdentity(name, version)
		if !concrete {
			c.Version = ""
		}
		parts := strings.SplitN(name, "/", 2)
		c.Name = parts[len(parts)-1]
		if len(parts) == 2 {
			c.Namespace = parts[0]
		}
		c.PURL = packageurl.NewPackageURL(packageurl.TypeNPM, c.Namespace, c.Name, c.Version, nil, "").ToString()
	} else {
		c.Version = ""
	}
	c.ID = inventory.ComponentID(c, b.doc.Origin)
	if existing := b.components[c.ID]; existing != nil {
		return existing
	}
	b.components[c.ID] = &c
	return &c
}

func (b *builder) add(state visit) inventory.Node {
	if node, ok := b.nodes[state]; ok {
		return node
	}
	e := b.entries[state.key]
	c := b.component(e)
	context := map[string]string{inventory.ContextEntry: b.options.Path, inventory.ContextModule: path.Dir(b.options.Path), contextInstall: e.key, contextRecord: e.canonical, contextScope: state.scope}
	ref := "packages:" + e.key
	if b.installed {
		ref = "installed:" + e.key
		delete(context, contextRecord)
		context["npm_real_path"] = e.canonical
		context["npm_manifest_path"] = b.manifestPath(e.key)
	}
	if state.project {
		ref = "project:" + e.key
		b.projects[c.ID] = true
	}
	node := inventory.Occurrence(*c, b.doc.Origin, ref, context)
	node.Project = state.project
	node.Evidence = b.evidence(e.key, "")
	b.doc.Nodes = append(b.doc.Nodes, node)
	b.nodes[state] = node
	b.observeOccurrence(state, node, *c, e)
	b.touched[e.key] = true
	item := work{state, node, e}
	b.queue = append(b.queue, item)
	b.suppressed(item, b.entries[e.canonical].meta)
	if state.project {
		if manifest, ok := b.manifests[e.key]; ok {
			b.compareManifest(item, manifest)
		}
	}
	return node
}

func (b *builder) build() error {
	for _, key := range sortedKeys(b.entries) {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		e := b.entries[key]
		if e.valid && !e.meta.Link && b.projectEntry(key) {
			b.add(visit{key: key, scope: runtimeScope, project: true})
		}
	}
	if err := b.drain(); err != nil {
		return b.retainLimited(err)
	}
	// Preserve disconnected installed facts, but do not fabricate root edges.
	for _, key := range sortedKeys(b.entries) {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		e := b.entries[key]
		if !e.valid || b.touched[key] || b.installed && !e.observed {
			continue
		}
		b.add(visit{key: key}) // No project path establishes an effective scope.
		b.issue(diagnosticOrphan, key, "Installed record has no verified importer path; directness remains unknown.", true, nil)
		if err := b.drain(); err != nil {
			return b.retainLimited(err)
		}
	}
	return nil
}

func (b *builder) drain() error {
	for b.position < len(b.queue) {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		item := b.queue[b.position]
		meta := b.entries[item.entry.canonical].meta
		reqs := requirements(meta, item.state.project)
		for b.next < len(reqs) {
			if b.relations == b.options.MaxRelations {
				return ErrLimit
			}
			b.relations++
			b.connect(item, reqs[b.next])
			b.next++
		}
		b.position++
		b.next = 0
	}
	return nil
}

func (b *builder) document() inventory.Document {
	for _, id := range sortedKeys(b.components) {
		c := *b.components[id]
		if b.projects[id] {
			b.doc.ProjectComponents = append(b.doc.ProjectComponents, c)
		} else {
			b.doc.Components = append(b.doc.Components, c)
		}
	}
	return b.doc
}

func (b *builder) evidence(key, name string) []inventory.Reference {
	kind, source := inventory.EvidenceLockfile, b.options.Path
	if b.installed {
		kind, source = inventory.EvidenceManifest, b.manifestPath(key)
	}
	return []inventory.Reference{{Kind: kind, AnalyzerID: b.engine(), OriginalName: name, NodeID: key, Location: &inventory.Location{Path: source, LineBase: -1, ColumnBase: -1}}}
}
func (b *builder) engine() string {
	if b.installed {
		return "scago-npm-installed"
	}
	return analyzer
}
func (b *builder) versionSource() string {
	if b.installed {
		return "installed_manifest"
	}
	return lockVersionSource
}
func (b *builder) projectEntry(key string) bool {
	if b.installed {
		return key == b.rootKey
	}
	return isImporter(key)
}
func (b *builder) manifestPath(key string) string {
	e := b.entries[key]
	if e != nil {
		if target := b.entries[e.canonical]; target != nil && target.manifest != "" {
			return target.manifest
		}
		if e.manifest != "" {
			return e.manifest
		}
	}
	if key == b.rootKey {
		return b.options.Path
	}
	return path.Join(key, manifestName)
}

func (b *builder) issue(code, key, message string, incomplete bool, occurrence *inventory.DiagnosticOccurrence) *inventory.Diagnostic {
	if b.installed {
		code = strings.Replace(code, "npm_lock_", "npm_installed_", 1)
	}
	impact := inventory.CoverageNone
	if incomplete {
		impact = inventory.CoverageIncomplete
	}
	d := inventory.Diagnostic{Code: code, Message: fmt.Sprintf("%s [%s]", message, key), Ecosystem: ecosystem, Category: inventory.DiagnosticCoverage, CoverageImpact: impact, Evidence: b.evidence(key, "")}
	if occurrence != nil {
		d.Occurrences = []inventory.DiagnosticOccurrence{*occurrence}
		d.AttributionComplete = true
	}
	b.doc.Diagnostics = append(b.doc.Diagnostics, d)
	return &b.doc.Diagnostics[len(b.doc.Diagnostics)-1]
}
