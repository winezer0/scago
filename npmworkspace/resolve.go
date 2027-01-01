// Package npmworkspace discovers independent npm projects in an explicit source
// snapshot and composes the existing lock and manifest parsers. It never installs.
package npmworkspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"

	"github.com/winezer0/scago/internal/npmdata"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
	"github.com/winezer0/scago/npmmanifest"
)

const (
	DefaultMaxEntries         = 100000
	DefaultMaxInputs          = 512
	DefaultMaxDepth           = 32
	DefaultMaxBytes           = 64 << 20
	DefaultMaxWorkspaceChecks = 100000
	analyzer                  = "scago-npm-workspace"
	manifestName              = "package.json"
	lockName                  = "package-lock.json"
	shrinkwrapName            = "npm-shrinkwrap.json"
	diagnosticDiscovery       = "npm_source_discovery_incomplete"
	diagnosticWorkspace       = "npm_workspace_selection_unverified"
	diagnosticManager         = "npm_source_manager_unsupported"
	reasonIndependent         = "independent_project"
	reasonCompanion           = "project_manifest"
	reasonCovered             = "lock_importer"
	reasonUnsupported         = "unsupported_package_manager"
	reasonShadowed            = "npm_shrinkwrap_precedence"
	reasonRetained            = "failed_lock_manifest_declarations"
	modulesName               = "node_modules"
)

var (
	ErrInput = errors.New("invalid npm source snapshot")
	ErrLimit = errors.New("npm source snapshot limit exceeded")
)

// Options selects a directory in the snapshot. Resolve requires Root explicitly;
// Analyze defaults an empty Root to ".". Positive limits may only reduce defaults. Entries
// counts directory entries and installed path checks, Inputs counts candidate
// files/installation roots. Bytes bounds cached file reads and installed
// directory/link text across projects. Parser limits remain enforced separately.
type Options struct {
	Root                                      string
	MaxEntries, MaxInputs, MaxDepth, MaxBytes int
	MaxWorkspaceChecks                        int
}

func (o Options) defaults() (Options, error) {
	if !npmdata.SafePath(o.Root) {
		return o, ErrInput
	}
	for _, item := range []struct {
		value *int
		limit int
	}{
		{&o.MaxEntries, DefaultMaxEntries}, {&o.MaxInputs, DefaultMaxInputs},
		{&o.MaxDepth, DefaultMaxDepth}, {&o.MaxBytes, DefaultMaxBytes},
		{&o.MaxWorkspaceChecks, DefaultMaxWorkspaceChecks},
	} {
		if *item.value == 0 {
			*item.value = item.limit
		}
		if *item.value < 1 || *item.value > item.limit {
			return o, ErrLimit
		}
	}
	return o, nil
}

type scan struct {
	ctx              context.Context
	options          Options
	files            *snapshot
	inputs           map[string]*inventory.AnalysisInput
	manifests        map[string]npmdata.Manifest
	results          inventory.Results
	analysis         inventory.Analysis
	diagnostics      []inventory.Diagnostic
	errs             []error
	workspaceGaps    map[string]bool
	workspaceChecks  int
	installations    map[string]bool
	remainingEntries int
}

// Resolve discovers package.json and npm lockfiles under Root, excluding VCS.
// Locks take precedence; without a lock, existing node_modules are observed.
// Installed links require fs.ReadLinkFS and are confined to the selected root;
// other source symlinks and special files are not followed. Use a
// confined FS (for example os.Root.FS) and keep the source snapshot stable; the
// caller owns it. All output paths are relative to Root. Discovery and reads are
// bounded and cancellation-aware; arbitrary blocking FS calls cannot be aborted.
// Bad locks do not silently fall back. Failed entries preserve other projects;
// the returned error accompanies a validated partial/failed Result. Discovery
// includes independent nested projects, even without a repository-root manifest.
// Use Analyze when the library should open and close a native directory instead.
func Resolve(ctx context.Context, sources fs.FS, options Options) (inventory.Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	o, err := options.defaults()
	if err == nil && sources == nil {
		err = ErrInput
	}
	if err != nil {
		return failure(err)
	}
	sources, err = confinedSub(ctx, sources, o.Root, o.MaxEntries)
	if err != nil {
		return failure(err)
	}
	s := &scan{ctx: ctx, options: o, inputs: map[string]*inventory.AnalysisInput{}, manifests: map[string]npmdata.Manifest{}, workspaceGaps: map[string]bool{}, results: inventory.Results{}, analysis: inventory.Analysis{Mode: inventory.AnalysisWorkspace, Root: o.Root, DiscoveryComplete: true}}
	s.installations = map[string]bool{}
	s.remainingEntries = o.MaxEntries
	s.files = &snapshot{source: sources, allowed: map[string]bool{}, data: map[string][]byte{}, failures: map[string]error{}, remaining: o.MaxBytes, ctx: ctx}
	s.discover()
	s.observeManifests()
	s.resolveProjects()
	return s.publish()
}

func failure(err error) (inventory.Result, error) {
	r, e := inventory.NewResult(inventory.Document{Source: inventory.SourceGenerated, Origin: inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: analyzer}}, inventory.Execution{Error: err})
	return r, errors.Join(err, e)
}

func (s *scan) issue(code, name, message string, err error) {
	s.diagnostics = append(s.diagnostics, inventory.Diagnostic{Code: code, Message: message, Ecosystem: "npm", Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete, Evidence: []inventory.Reference{{Location: &inventory.Location{Path: name, LineBase: -1, ColumnBase: -1}}}})
	if err != nil {
		s.errs = append(s.errs, err)
	}
}

func (s *scan) names() []string {
	names := make([]string, 0, len(s.inputs))
	for name := range s.inputs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *scan) resolveProjects() {
	covered := map[string][]string{}
	declarationsOnly := map[string]bool{}
	cover := func(manifest, entry string) {
		if s.inputs[manifest] != nil && !slices.Contains(covered[manifest], entry) {
			covered[manifest] = append(covered[manifest], entry)
		}
	}
	// Parent locks precede descendants, including when lexical directory names
	// would sort before a parent's package-lock filename.
	names := s.names()
	sort.SliceStable(names, func(i, j int) bool { return depth(path.Dir(names[i])) < depth(path.Dir(names[j])) })
	for _, name := range names {
		if !isLock(path.Base(name)) {
			continue
		}
		if path.Base(name) == lockName && s.inputs[path.Join(path.Dir(name), shrinkwrapName)] != nil {
			s.inputs[name].Role, s.inputs[name].Reason = inventory.InputExcluded, reasonShadowed
			continue
		}
		r, err := npmlock.Resolve(s.ctx, s.files, npmlock.Options{Path: name})
		m := path.Join(path.Dir(name), manifestName)
		retain := s.canRetainManifest(m, r, err)
		s.addProject(name, r, err)
		r = s.results[name]
		if err == nil && r.Status != inventory.StatusFailed {
			for _, n := range r.Document.Nodes {
				if !n.Project {
					continue
				}
				m := path.Join(path.Dir(name), n.Context[npmlock.ContextInstallPath], manifestName)
				cover(m, name)
			}
		}
		// A failed lock stays authoritative for failure and installation exclusion.
		// Its readable manifest can independently retain declarations, not versions.
		if retain {
			declarationsOnly[m] = true
		} else {
			cover(m, name)
		}
	}
	for _, name := range s.names() {
		if path.Base(name) != manifestName {
			continue
		}
		entries := covered[name]
		if len(entries) > 0 {
			for _, entry := range entries {
				s.attach(name, entry)
			}
			s.selectInstallation(name, entries[0], false)
			if !declarationsOnly[name] {
				continue
			}
		}
		owners := s.inputs[name].Owners
		if len(entries) > 0 {
			owners = nil // The ancestor's usable lock already covers this member.
		}
		for _, owner := range owners {
			for _, lock := range []string{lockName, shrinkwrapName} {
				if _, exists := s.results[path.Join(path.Dir(owner), lock)]; exists {
					s.issue(diagnosticWorkspace, name, "Declared workspace is not covered by its owner's usable lock result; its manifest is retained independently.", nil)
					break
				}
			}
		}
		installed := !declarationsOnly[name] && s.installations[path.Join(path.Dir(name), modulesName)]
		var r inventory.Result
		var err error
		if installed {
			r, err = s.resolveInstalled(name)
		} else {
			r, err = npmmanifest.Resolve(s.ctx, s.files, npmmanifest.Options{Path: name})
		}
		if !installed && err == nil && s.analysis.DiscoveryComplete && !s.workspaceGaps[name] {
			// Only the workspace discovery gap has been discharged. Bundled
			// metadata and unresolved version diagnostics remain authoritative.
			r.Document.Diagnostics = slices.DeleteFunc(r.Document.Diagnostics, func(d inventory.Diagnostic) bool {
				return d.Code == npmmanifest.DiagnosticCoverageUnverified && d.Context[npmmanifest.ContextUnverifiedField] == "workspaces"
			})
			r, err = inventory.NewResult(r.Document, inventory.Execution{Status: inventory.StatusComplete})
		}
		s.addProject(name, r, err)
		if declarationsOnly[name] {
			s.inputs[name].Reason = reasonRetained
			for i := range s.inputs[name].Selections {
				if s.inputs[name].Selections[i].Entry == name {
					s.inputs[name].Selections[i].Reason = reasonRetained
				}
			}
			s.selectInstallation(name, name, false)
		} else if installed {
			s.selectInstallation(name, name, true)
		}
	}
	// A detached installation still contains facts even if its root manifest is
	// absent. An adjacent lock remains authoritative, including when it is bad.
	for _, name := range s.names() {
		if !s.installations[name] || s.inputs[name].Role != inventory.InputUnselected {
			continue
		}
		manifest := path.Join(path.Dir(name), manifestName)
		if entries := covered[manifest]; len(entries) > 0 {
			s.selectInstallation(manifest, entries[0], false)
			continue
		}
		lock := path.Join(path.Dir(name), shrinkwrapName)
		if _, ok := s.results[lock]; !ok {
			lock = path.Join(path.Dir(name), lockName)
		}
		if _, ok := s.results[lock]; ok {
			s.selectInstallation(manifest, lock, false)
			continue
		}
		r, err := s.resolveInstalled(manifest)
		s.addProject(name, r, err)
		s.inputs[name].Snapshot = r.Document.Origin.InputFingerprint
	}
}

func (s *scan) addProject(name string, r inventory.Result, err error) {
	if r.Status == "" {
		r, _ = failure(errors.Join(ErrInput, err))
	}
	if !s.fits(r) {
		err = errors.Join(err, fmt.Errorf("%w: aggregate graph capacity at %s", ErrLimit, name))
		r, _ = failure(err)
	}
	s.inputs[name].Role, s.inputs[name].Reason = inventory.InputEntry, reasonIndependent
	s.inputs[name].Selections = append(s.inputs[name].Selections, inventory.InputSelection{Entry: name, State: inventory.SelectionActive, Reason: reasonIndependent, Conditions: []string{name}})
	s.results[name] = r
	if err != nil {
		s.errs = append(s.errs, fmt.Errorf("%s: %w", name, err))
	}
	codes := []string{}
	for _, d := range r.AllDiagnostics() {
		codes = append(codes, d.Code)
	}
	complete := s.analysis.DiscoveryComplete && !s.workspaceGaps[name]
	if isLock(path.Base(name)) {
		complete = complete && !s.workspaceGaps[path.Join(path.Dir(name), manifestName)]
	}
	s.analysis.Projects = append(s.analysis.Projects, inventory.ProjectAnalysis{Entry: name, Status: r.Status, SelectionComplete: complete, DiagnosticCodes: codes})
}

func (s *scan) attach(name, entry string) {
	input := s.inputs[name]
	input.Role, input.Reason = inventory.InputModule, reasonCovered
	if _, ok := s.manifests[name]; !ok {
		input.Role = inventory.InputInvalid
	}
	if path.Dir(name) == path.Dir(entry) {
		input.Reason = reasonCompanion
	}
	input.Selections = append(input.Selections, inventory.InputSelection{Entry: entry, State: inventory.SelectionActive, Reason: input.Reason, Conditions: []string{entry}})
	if len(input.Selections) > 1 {
		input.Reason = reasonCovered
	}
	for i := range s.analysis.Projects {
		if s.analysis.Projects[i].Entry == entry {
			s.analysis.Projects[i].Modules = append(s.analysis.Projects[i].Modules, name)
			if s.workspaceGaps[name] {
				s.analysis.Projects[i].SelectionComplete = false
			}
		}
	}
}

func (s *scan) publish() (inventory.Result, error) {
	for _, name := range s.names() {
		input := *s.inputs[name]
		if data, ok := s.files.data[name]; ok {
			hash := sha256.Sum256(data)
			input.Snapshot = hex.EncodeToString(hash[:])
		}
		s.analysis.Inputs = append(s.analysis.Inputs, input)
	}
	sort.Slice(s.analysis.Projects, func(i, j int) bool { return s.analysis.Projects[i].Entry < s.analysis.Projects[j].Entry })
	doc := inventory.Merge(s.results)
	// Merge's keys normally denote analyzers. Here they denote independent
	// entries; don't publish source filenames as engine identifiers.
	for i := range doc.Components {
		doc.Components[i].SourceEngines = []string{analyzer}
	}
	doc.Analysis = &s.analysis
	doc.Diagnostics = append(doc.Diagnostics, s.diagnostics...)
	hash := sha256.New()
	for _, input := range s.analysis.Inputs {
		fmt.Fprintf(hash, "%d:%s:%s:%s;", len(input.Path), input.Path, input.Role, input.Snapshot)
	}
	// Installation fingerprints include observed directory listings, links and
	// manifests, not just the source-discovery input paths.
	for _, name := range s.names() {
		if r, ok := s.results[name]; ok {
			fmt.Fprintf(hash, "%d:%s:%s;", len(name), name, r.Document.Origin.InputFingerprint)
		}
	}
	origin := inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: analyzer, AnalyzerVersion: inventory.ModuleVersion("github.com/winezer0/scago"), InputFingerprint: hex.EncodeToString(hash.Sum(nil))}
	doc = inventory.WithOrigin(doc, origin)
	status := inventory.StatusComplete
	if len(s.results) > 0 {
		allFailed := true
		for _, r := range s.results {
			allFailed = allFailed && r.Status == inventory.StatusFailed
		}
		if allFailed {
			status = inventory.StatusFailed
		}
	}
	r, err := inventory.NewResult(doc, inventory.Execution{Status: status, Error: errors.Join(s.errs...)})
	return r, errors.Join(append(s.errs, err)...)
}

func isLock(name string) bool { return name == lockName || name == shrinkwrapName }

// Each project is admitted atomically under the shared publication limits.
// Counting repeated identities conservatively avoids building an invalid merge;
// earlier admitted projects and every discovered input remain available.
func (s *scan) fits(next inventory.Result) bool {
	components, nodes, relations, declarations, decisions := 0, 0, 0, 0, 0
	count := func(d inventory.Document) {
		components += len(d.Components) + len(d.ProjectComponents)
		nodes += len(d.Nodes)
		relations += len(d.Relations)
		declarations += len(d.Declarations)
		decisions += len(d.Decisions)
		for _, list := range [][]inventory.Component{d.Components, d.ProjectComponents} {
			for _, c := range list {
				declarations += len(c.Declarations)
			}
		}
	}
	for _, result := range s.results {
		count(result.Document)
	}
	count(next.Document)
	return components <= inventory.DefaultMaxComponents && nodes <= inventory.DefaultMaxNodes && relations <= inventory.DefaultMaxEdges && declarations <= inventory.DefaultMaxEdges && decisions <= inventory.DefaultMaxEdges
}
