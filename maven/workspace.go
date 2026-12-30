package maven

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

const (
	workspaceRoot                = "."
	reasonIndependent            = "independent_entry"
	reasonSelected               = "selected_module"
	reasonNotSelected            = "declared_module_not_selected"
	reasonInvalid                = "invalid_or_unreadable_pom"
	reasonXMLInvalid             = "invalid_pom_xml"
	reasonArtifactMissing        = "missing_artifact_id"
	reasonSourceLimit            = "source_parser_limit"
	reasonSourceMissing          = "source_not_found"
	reasonSourceDenied           = "source_permission_denied"
	reasonWorkspaceExcluded      = "excluded_version_control_directory"
	reasonSymlink                = "symbolic_link_not_traversed"
	reasonCycle                  = "cyclic_module_ownership_entry"
	reasonDiscoveryLimit         = "discovery_model_limit"
	diagnosticWorkspaceDiscovery = "mvn_workspace_discovery_incomplete"
	diagnosticWorkspaceEntry     = "mvn_workspace_entry_failed"
	diagnosticWorkspaceOwnership = "mvn_workspace_ownership_unresolved"
	workspaceDiscoveryMessage    = "Some workspace paths could not be inspected; discovery is incomplete."
	workspaceEntryMessage        = "An independent Maven entry could not be resolved; other entries were retained."
	workspaceOwnershipMessage    = "A declared module boundary could not be resolved; independent candidates were retained."
	invalidWorkspacePath         = "workspace resolution requires Path to be empty or ."
)

// workspacePlan owns file-path selection only. Reactor GAV indexes and effective
// models are deliberately absent: those belong to each resolveGraphs execution.
type workspacePlan struct {
	sources         *projectSources
	analysis        inventory.Analysis
	inputs          map[string]*inventory.AnalysisInput
	children        map[string][]string
	failures        map[string]error
	inputIssues     map[string][]inventory.Diagnostic
	moduleEvidence  map[string][]declaredModule
	selectionTraces map[string]moduleSelectionTrace
	diagnostics     []inventory.Diagnostic
}

func resolveWorkspace(ctx context.Context, files fs.FS, options ResolveOptions) (inventory.Result, error) {
	prepared, err := prepareWorkspace(ctx, files, options)
	if err != nil {
		return inventory.Result{}, err
	}
	defer prepared.plan.sources.release()
	result, err := prepared.plan.resolve(ctx, prepared.options, prepared.entries, prepared.targets)
	if err != nil {
		return inventory.Result{}, err
	}
	return prepared.plan.sources.publishResources(result)
}

type preparedWorkspace struct {
	plan    *workspacePlan
	options ResolveOptions
	entries []string
	targets []mavenversion.JDKTarget
}

func prepareWorkspace(ctx context.Context, files fs.FS, options ResolveOptions) (*preparedWorkspace, error) {
	if options.Path != "" && options.Path != workspaceRoot {
		return nil, fmt.Errorf(invalidWorkspacePath)
	}
	options, err := prepareResolution(options)
	if err != nil {
		return nil, err
	}
	targets, err := mavenversion.Targets(options.Environment.JDK, options.Environment.JDKPolicy)
	if err != nil {
		return nil, err
	}
	callerSnapshot := options.Origin.InputSnapshot
	options.Path = DefaultPath
	options.Options, err = sourceOptions(nil, options.Options)
	if err != nil {
		return nil, err
	}
	options.Path = workspaceRoot
	plan := &workspacePlan{sources: newProjectSources(files, options), inputs: map[string]*inventory.AnalysisInput{}, children: map[string][]string{}, failures: map[string]error{}, inputIssues: map[string][]inventory.Diagnostic{}, moduleEvidence: map[string][]declaredModule{}, selectionTraces: map[string]moduleSelectionTrace{},
		analysis: inventory.Analysis{Mode: inventory.AnalysisWorkspace, Root: workspaceRoot, DiscoveryComplete: true}}
	accepted := false
	defer func() {
		if !accepted {
			plan.sources.release()
		}
	}()
	if err := plan.discover(ctx); err != nil {
		return nil, err
	}
	if err := plan.declareOwners(ctx, targets); err != nil {
		return nil, err
	}
	entries := plan.entries()
	// Fingerprint discovered paths and accepted bytes, rather than the first POM
	// encountered. Caller-supplied snapshot identifiers remain authoritative.
	var fingerprint strings.Builder
	for _, name := range plan.names() {
		input := plan.inputs[name]
		fmt.Fprintf(&fingerprint, "%s\x00%s\x00%s\n", name, input.Snapshot, input.Reason)
	}
	options.Origin.InputSnapshot = callerSnapshot
	bound, err := sourceOptions([]byte(fingerprint.String()), Options{Origin: options.Origin})
	if err != nil {
		return nil, err
	}
	options.Origin = bound.Origin
	plan.sources.options.Origin = bound.Origin
	accepted = true
	return &preparedWorkspace{plan: plan, options: options, entries: entries, targets: targets}, nil
}

func (plan *workspacePlan) names() []string {
	names := make([]string, 0, len(plan.inputs))
	for name := range plan.inputs {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (plan *workspacePlan) discover(ctx context.Context) error {
	err := fs.WalkDir(plan.sources.fs, workspaceRoot, func(name string, item fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			plan.inputs[name] = &inventory.AnalysisInput{Path: name, Role: inventory.InputExcluded, Reason: reasonInvalid}
			plan.discoveryIssue(name)
			return nil
		}
		if item.IsDir() && excludedWorkspaceDirectory(item.Name()) {
			plan.inputs[name] = &inventory.AnalysisInput{Path: name, Role: inventory.InputExcluded, Reason: reasonWorkspaceExcluded}
			return fs.SkipDir
		}
		if item.Type()&fs.ModeSymlink != 0 {
			plan.inputs[name] = &inventory.AnalysisInput{Path: name, Role: inventory.InputExcluded, Reason: reasonSymlink}
			plan.discoveryIssue(name)
			return nil
		}
		if !item.IsDir() && item.Name() == DefaultPath {
			plan.readInput(ctx, name)
		}
		return nil
	})
	return errors.Join(err, ctx.Err())
}

func excludedWorkspaceDirectory(name string) bool {
	switch name {
	case ".git", ".hg", ".svn":
		return true
	}
	return false
}

func (plan *workspacePlan) readInput(ctx context.Context, name string) {
	input := &inventory.AnalysisInput{Path: name, Role: inventory.InputInvalid, Reason: reasonInvalid}
	plan.inputs[name] = input
	model, snapshot, err := plan.sources.readWithSnapshot(ctx, name)
	input.Snapshot = snapshot
	if err != nil {
		plan.failures[name] = err
		input.Reason = sourceFailureReason(err)
		plan.inputIssues[name] = append(plan.inputIssues[name], diagnostic(diagnosticWorkspaceDiscovery, workspaceDiscoveryMessage, name))
		return
	}
	if text(model.pom.ArtifactID) == "" {
		input.Reason = reasonArtifactMissing
		plan.failures[name] = ErrInvalidPOM
		plan.inputIssues[name] = append(plan.inputIssues[name], diagnostic(diagnosticWorkspaceDiscovery, workspaceDiscoveryMessage, name))
		return
	}
	input.Role, input.Reason = inventory.InputUnselected, reasonNotSelected
}

func sourceFailureReason(err error) string {
	var resource *metadataLimitError
	if errors.As(err, &resource) {
		return resource.code
	}
	switch {
	case errors.Is(err, errResolutionBudget):
		return reasonDiscoveryLimit
	case errors.Is(err, ErrInvalidPOM):
		return reasonXMLInvalid
	case errors.Is(err, ErrLimit):
		return reasonSourceLimit
	case errors.Is(err, fs.ErrNotExist):
		return reasonSourceMissing
	case errors.Is(err, fs.ErrPermission):
		return reasonSourceDenied
	default:
		return reasonInvalid
	}
}

func (plan *workspacePlan) discoveryIssue(name string) {
	plan.analysis.DiscoveryComplete = false
	plan.diagnostics = append(plan.diagnostics, diagnostic(diagnosticWorkspaceDiscovery, workspaceDiscoveryMessage, name))
}

func (plan *workspacePlan) resolve(ctx context.Context, options ResolveOptions, entries []string, targets []mavenversion.JDKTarget) (inventory.Result, error) {
	document := inventory.Document{Origin: options.Origin, Source: inventory.SourceGenerated, Diagnostics: plan.diagnostics, Resolution: options.resolutionContext}
	relevant := map[string]bool{}
	for _, entry := range entries {
		relevant[entry] = true
		project := inventory.ProjectAnalysis{Entry: entry, Status: inventory.StatusFailed}
		part, trace, err := plan.resolveEntry(ctx, options, entry, targets)
		if ctx.Err() != nil {
			return inventory.Result{}, ctx.Err()
		}
		if err != nil {
			issue := entryFailure(entry, err)
			document.Diagnostics = append(document.Diagnostics, issue)
			project.DiagnosticCodes = []string{issue.Code}
		} else {
			project.Status = part.Status
			project.Modules = trace.modules
			project.DiagnosticCodes = projectDiagnosticCodes(part.AllDiagnostics())
			appendDocument(&document, part.Document)
			plan.selectModules(ctx, trace.conditions)
			markResolutionInputs(relevant, project.Modules, part.AllDiagnostics())
			for name := range trace.conditions {
				relevant[name] = true
			}
		}
		project.SelectionComplete = plan.recordSelections(ctx, entry, trace)
		plan.analysis.Projects = append(plan.analysis.Projects, project)
	}
	if err := ctx.Err(); err != nil {
		return inventory.Result{}, err
	}
	plan.publishInputIssues(&document, relevant)
	plan.publishSelectionDiagnostics(&document)
	for _, name := range plan.names() {
		input := *plan.inputs[name]
		slices.Sort(input.Owners)
		plan.analysis.Inputs = append(plan.analysis.Inputs, input)
	}
	document.Analysis = &plan.analysis
	status := inventory.StatusComplete
	if len(entries) > 0 && len(document.Nodes) == 0 {
		status = inventory.StatusFailed
	}
	return inventory.NewResult(document, inventory.Execution{Status: status})
}

func markResolutionInputs(relevant map[string]bool, modules []string, issues []inventory.Diagnostic) {
	for _, name := range modules {
		relevant[name] = true
	}
	for _, issue := range issues {
		relevant[issue.POM] = true
	}
}

// Publish source/ownership failures only when the completed entry selection
// needs that input. Structural discovery alone must not activate a profile.
func (plan *workspacePlan) publishInputIssues(document *inventory.Document, relevant map[string]bool) {
	for _, name := range plan.names() {
		input := plan.inputs[name]
		if !relevant[name] {
			if input.Role == inventory.InputInvalid && len(input.Owners) > 0 {
				input.Role, input.Reason = inventory.InputUnselected, reasonNotSelected
			}
			continue
		}
		if len(plan.inputIssues[name]) > 0 {
			plan.analysis.DiscoveryComplete = false
			document.Diagnostics = append(document.Diagnostics, plan.inputIssues[name]...)
		}
	}
}

func (plan *workspacePlan) selectModules(ctx context.Context, modules map[string][]string) {
	for name := range modules {
		if plan.inputs[name] == nil {
			plan.readInput(ctx, name)
		}
		if plan.inputs[name].Role == inventory.InputUnselected {
			plan.inputs[name].Role, plan.inputs[name].Reason = inventory.InputModule, reasonSelected
		}
	}
}

func (plan *workspacePlan) resolveEntry(ctx context.Context, options ResolveOptions, entry string, targets []mavenversion.JDKTarget) (inventory.Result, moduleSelectionTrace, error) {
	if err := plan.failures[entry]; err != nil {
		return inventory.Result{}, moduleSelectionTrace{}, err
	}
	options.Path, options.entry = entry, entry
	// Raw resources are immutable across entries. Configuration and extension
	// discovery belong to the entry, just like its effective models and reactor.
	sources := *plan.sources
	sources.options = options
	sources.coreExtensions = nil
	sources.readCoreExtensions(ctx)
	return resolveGraphs(ctx, &sources, options, targets)
}

func entryFailure(entry string, err error) inventory.Diagnostic {
	var resource *metadataLimitError
	if errors.As(err, &resource) {
		return resource.diagnostic()
	}
	if errors.Is(err, ErrInvalidPOM) || errors.Is(err, ErrLimit) {
		return diagnostic(diagnosticInvalidModel, invalidModelMessage, entry)
	}
	if errors.Is(err, errResolutionBudget) {
		return budgetDiagnostic(entry)
	}
	if errors.Is(err, errModelCycle) {
		return diagnostic(diagnosticModelCycle, modelCycleMessage, entry)
	}
	return diagnostic(diagnosticWorkspaceEntry, workspaceEntryMessage, entry)
}

func projectDiagnosticCodes(issues []inventory.Diagnostic) []string {
	var codes []string
	for _, issue := range issues {
		if !slices.Contains(codes, issue.Code) {
			codes = append(codes, issue.Code)
		}
	}
	slices.Sort(codes)
	return codes
}
