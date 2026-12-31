// Package npmmanifest observes explicit package.json declarations without
// resolving versions, discovering installed packages or executing commands.
package npmmanifest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	packageurl "github.com/package-url/packageurl-go"
	"github.com/winezer0/scago/internal/npmdata"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmsource"
)

const (
	DefaultMaxBytes        = 16 << 20
	DefaultMaxDeclarations = 200000
	analyzer               = "scago-npm-manifest"
	// DiagnosticCoverageUnverified identifies unexpanded manifest metadata.
	DiagnosticCoverageUnverified = "npm_manifest_coverage_unverified"
	// ContextUnverifiedField names the manifest field whose closure is unknown.
	ContextUnverifiedField = "npm_manifest_field"
)

var (
	ErrInput = errors.New("invalid npm manifest input")
	ErrLimit = errors.New("npm manifest input limit exceeded")
)

// Options requires an explicit root-relative manifest. Limits only reduce defaults.
type Options struct {
	Path            string
	MaxBytes        int
	MaxDeclarations int
}

// Resolve reads exactly one manifest from a caller-owned stable snapshot.
// Dependencies are standalone declarations, never effective installed nodes.
// Neither an exact requirement nor a source URL establishes a selected version.
// Use os.Root.FS when filesystem symlinks must be confined. Arbitrary FS reads
// cannot be forcibly interrupted; cancellation is checked at read/work boundaries.
func Resolve(ctx context.Context, sources fs.FS, options Options) (inventory.Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	origin := inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: analyzer, AnalyzerVersion: inventory.ModuleVersion("github.com/winezer0/scago")}
	fail := func(err error) (inventory.Result, error) {
		r, e := inventory.NewResult(inventory.Document{Source: inventory.SourceGenerated, Origin: origin}, inventory.Execution{Error: err})
		return r, errors.Join(err, e)
	}
	if options.MaxBytes == 0 {
		options.MaxBytes = DefaultMaxBytes
	}
	if options.MaxDeclarations == 0 {
		options.MaxDeclarations = DefaultMaxDeclarations
	}
	if sources == nil || !npmdata.SafePath(options.Path) || options.Path == "." {
		return fail(ErrInput)
	}
	if options.MaxBytes < 1 || options.MaxBytes > DefaultMaxBytes || options.MaxDeclarations < 1 || options.MaxDeclarations > DefaultMaxDeclarations {
		return fail(ErrLimit)
	}
	data, err := npmdata.Read(ctx, sources, options.Path, options.MaxBytes, ErrInput, ErrLimit)
	if err != nil {
		return fail(err)
	}
	m, err := npmdata.DecodeManifest(data, ErrInput, ErrLimit)
	if err != nil {
		return fail(err)
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "%d:%s:%d:", len(options.Path), options.Path, len(data))
	hash.Write(data)
	origin.InputFingerprint = hex.EncodeToString(hash.Sum(nil))
	evidence := []inventory.Reference{{Kind: inventory.EvidenceManifest, AnalyzerID: analyzer, Location: &inventory.Location{Path: options.Path, LineBase: -1, ColumnBase: -1}}}
	c := inventory.Component{Name: m.Name, Ecosystem: "npm", BOMRef: options.Path, SourceEngines: []string{analyzer}, Evidence: evidence}
	if c.Name == "" {
		c.Name = "root"
	}
	if npmsource.ValidIdentity(m.Name, "0.0.0") {
		c.PURL = subject(m.Name)
		if npmsource.ValidIdentity(m.Name, m.Version) {
			c.Version = m.Version
			c.VersionSource = "package.json"
			parts := strings.SplitN(m.Name, "/", 2)
			ns := ""
			if len(parts) == 2 {
				ns = parts[0]
			}
			c.PURL = packageurl.NewPackageURL(packageurl.TypeNPM, ns, parts[len(parts)-1], m.Version, nil, "").ToString()
		}
	}
	if strings.HasPrefix(c.Name, "@") && strings.Contains(c.Name, "/") {
		parts := strings.SplitN(c.Name, "/", 2)
		c.Namespace, c.Name = parts[0], parts[1]
	}
	c.ID = inventory.ComponentID(c, origin)
	node := inventory.Occurrence(c, origin, "project:"+options.Path, map[string]string{inventory.ContextEntry: options.Path, inventory.ContextModule: path.Dir(options.Path)})
	node.Project = true
	node.Evidence = evidence
	doc := inventory.Document{Source: inventory.SourceGenerated, Origin: origin, ProjectComponents: []inventory.Component{c}, Nodes: []inventory.Node{node}}
	doc.Decisions, doc.Diagnostics = inventory.NPMOverrideObservations(m.Overrides, options.Path, true)
	issue := func(code, message string, occurrences []inventory.DiagnosticOccurrence) {
		doc.Diagnostics = append(doc.Diagnostics, inventory.Diagnostic{Code: code, Message: message, Ecosystem: "npm", Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete, AttributionComplete: len(occurrences) > 0, Occurrences: occurrences, Evidence: evidence})
	}
	for _, item := range []struct {
		name string
		raw  json.RawMessage
	}{{"workspaces", m.Workspaces}, {"bundledDependencies", m.Bundled}, {"bundleDependencies", m.Bundle}} {
		v := strings.TrimSpace(string(item.raw))
		if v != "" && v != "null" && v != "false" && v != "[]" && v != "{}" {
			issue(DiagnosticCoverageUnverified, item.name+" retained in the explicit input; its closure was not explored.", nil)
			doc.Diagnostics[len(doc.Diagnostics)-1].Context = map[string]string{ContextUnverifiedField: item.name}
		}
	}
	var workErr error
	for i, req := range npmdata.Declarations(m, true) {
		if workErr = ctx.Err(); workErr != nil {
			break
		}
		if i == options.MaxDeclarations {
			workErr = ErrLimit
			break
		}
		scope := "runtime"
		if req.Kind == "devDependencies" {
			scope = inventory.ScopeDevelopment
		}
		reason := "npm_manifest_not_resolved"
		_, shadowed := m.OptionalDependencies[req.Name]
		shadowed = shadowed && (req.Kind == "dependencies" || req.Kind == "devDependencies")
		if shadowed {
			reason = inventory.ReasonNPMOptionalPrecedence
		}
		e := evidence[0]
		e.OriginalName = req.Name
		d := inventory.Declaration{NodeID: node.ID, OwnerPURL: c.PURL, Version: req.Version, DeclaredScope: req.Kind, Scope: scope, EffectiveScope: scope, Optional: &req.Optional, Disposition: inventory.DeclarationNotPropagated, Reason: reason, Evidence: []inventory.Reference{e}, Context: map[string]string{"npm_declared_name": req.Name}}
		name, _, alias := npmdata.AliasTarget(req.Version)
		if !alias {
			name = req.Name
		}
		if npmsource.ValidIdentity(req.Name, "0.0.0") {
			d.SubjectPURL = subject(name)
		}
		d.ID = inventory.DeclarationID("", d)
		doc.Declarations = append(doc.Declarations, d)
		if !shadowed {
			issue(inventory.DiagnosticDependencyVersionUnresolved, fmt.Sprintf("Requirement %q=%q has no observed installation; no selected version was inferred.", req.Name, req.Version), []inventory.DiagnosticOccurrence{{DeclarationRef: d.ID, Scope: scope}})
		}
	}
	if workErr != nil {
		issue("npm_manifest_incomplete", workErr.Error(), nil)
	}
	r, publishErr := inventory.NewResult(doc, inventory.Execution{Status: inventory.StatusComplete, Error: workErr})
	return r, errors.Join(workErr, publishErr)
}

func subject(name string) string {
	if !npmsource.ValidIdentity(name, "0.0.0") {
		return ""
	}
	parts := strings.SplitN(name, "/", 2)
	namespace := ""
	if len(parts) == 2 {
		namespace = parts[0]
	}
	return packageurl.NewPackageURL(packageurl.TypeNPM, namespace, parts[len(parts)-1], "", nil, "").ToString()
}
