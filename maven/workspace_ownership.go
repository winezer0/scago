package maven

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"slices"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

func (plan *workspacePlan) declareOwners(ctx context.Context, targets []mavenversion.JDKTarget) error {
	visited := map[string]bool{}
	for {
		pending := false
		for _, name := range plan.names() {
			// Identity validation and structural ownership are independent. A
			// parseable POM without artifactId can still declare child modules.
			if visited[name] || plan.inputs[name].Role == inventory.InputExcluded || plan.sources.accepted[name] == nil {
				continue
			}
			visited[name], pending = true, true
			if err := plan.probeModules(ctx, name, targets); err != nil {
				return err
			}
		}
		if !pending {
			return ctx.Err()
		}
	}
}

func (plan *workspacePlan) probeModules(ctx context.Context, name string, targets []mavenversion.JDKTarget) error {
	source := plan.sources.accepted[name]
	groups, err := moduleDeclarations(source)
	if err != nil {
		plan.ownershipIssue(name)
	}
	if len(groups) == 0 {
		return nil
	}
	options := plan.sources.options
	options.Path, options.entry = name, name
	_, _, err = mavenversion.Explore(mavenversion.WithTargetOS(ctx, options.Environment.OS), targets, options.Exploration, func(branch context.Context) (inventory.Document, error) {
		r := newResolution(branch, plan.sources, options)
		r.discovering = true // Structural discovery must not resolve BOMs or dependencies.
		model, err := r.fileModel(name)
		if err != nil {
			return inventory.Document{}, err
		}
		var children []declaredModule
		unresolved := false
		for _, group := range groups {
			paths, unknown := declaredModulePaths(r, model, group)
			children = append(children, paths...)
			unresolved = unresolved || unknown
		}
		// Provisional interpolation can refer to a different child. Commit only
		// completed branches, exactly as the dependency resolver does.
		if mavenversion.ScenarioFrom(branch).PendingCondition() == "" {
			plan.recordChildren(branch, name, children)
			if unresolved {
				plan.ownershipIssue(name)
			}
		}
		return inventory.Document{}, nil
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		plan.ownershipIssue(name)
		var limit *mavenversion.ScenarioLimitError
		if errors.As(err, &limit) {
			plan.inputIssues[name] = append(plan.inputIssues[name], limit.Diagnostic())
		}
	}
	return nil
}

// moduleGroup retains each inactive profile's own properties. Declaring a module
// establishes ownership, but does not activate that profile or its dependencies.
type moduleGroup struct {
	modules    []Field
	properties *Element
	profile    string
}

type declaredModule struct {
	path     string
	profile  string
	evidence inventory.Reference
}

func moduleDeclarations(source *sourceModel) ([]moduleGroup, error) {
	var groups []moduleGroup
	if len(source.pom.Modules) > 0 {
		groups = append(groups, moduleGroup{modules: source.pom.Modules})
	}
	var invalid error
	for _, element := range source.pom.Profiles {
		var profile modelProfile
		if err := xml.Unmarshal([]byte("<profile>"+element.Content+"</profile>"), &profile); err != nil {
			invalid = errors.Join(invalid, err)
			continue
		}
		if len(profile.Modules) > 0 {
			groups = append(groups, moduleGroup{modules: profile.Modules, properties: profile.Properties, profile: profile.ID})
		}
	}
	return groups, invalid
}

func declaredModulePaths(r *resolution, base *effectiveModel, group moduleGroup) ([]declaredModule, bool) {
	model := *base
	model.properties = cloneProperties(base.properties)
	for key, value := range propertyMap(group.properties, base.reference) {
		model.properties[key] = value
	}
	r.userProperties(&model)
	var names []declaredModule
	unresolved := false
	for index, module := range group.modules {
		name, valid := modulePath(&model, module)
		if !valid {
			unresolved = true
			continue
		}
		reference := base.reference
		reference.NodeID = fmt.Sprintf("modules/%d", index)
		if group.profile != "" {
			reference.NodeID = fmt.Sprintf("profiles/%s/modules/%d", group.profile, index)
		}
		reference.OriginalName = module.Value
		names = append(names, declaredModule{path: name, profile: group.profile, evidence: reference})
	}
	return names, unresolved
}

func (plan *workspacePlan) recordChildren(ctx context.Context, owner string, declarations []declaredModule) {
	for _, declaration := range declarations {
		name := declaration.path
		if !slices.Contains(plan.children[owner], name) {
			plan.children[owner] = append(plan.children[owner], name)
		}
		if plan.inputs[name] == nil {
			plan.readInput(ctx, name)
		}
		if !slices.Contains(plan.inputs[name].Owners, owner) {
			plan.inputs[name].Owners = append(plan.inputs[name].Owners, owner)
		}
		if !slices.ContainsFunc(plan.moduleEvidence[name], func(item declaredModule) bool {
			ref := item.evidence
			return ref.NodeID == declaration.evidence.NodeID && ref.Location.Path == owner && ref.OriginalName == declaration.evidence.OriginalName
		}) {
			plan.moduleEvidence[name] = append(plan.moduleEvidence[name], declaration)
		}
	}
}

func (plan *workspacePlan) ownershipIssue(name string) {
	plan.inputIssues[name] = append(plan.inputIssues[name], diagnostic(diagnosticWorkspaceOwnership, workspaceOwnershipMessage, name))
}

func (plan *workspacePlan) entries() []string {
	var entries []string
	covered := map[string]bool{}
	for _, name := range plan.names() {
		input := plan.inputs[name]
		if input.Role != inventory.InputExcluded && len(input.Owners) == 0 {
			entries = append(entries, name)
			plan.cover(name, covered)
		}
	}
	for _, name := range plan.names() {
		if covered[name] || plan.inputs[name].Role == inventory.InputExcluded {
			continue
		}
		entry := plan.cyclicEntry(name, covered)
		entries = append(entries, entry)
		plan.inputs[entry].Reason = reasonCycle
		plan.diagnostics = append(plan.diagnostics, diagnostic(diagnosticModelCycle, modelCycleMessage, entry))
		plan.cover(entry, covered)
	}
	slices.Sort(entries)
	for _, entry := range entries {
		input := plan.inputs[entry]
		if input.Role != inventory.InputInvalid && input.Reason != reasonCycle {
			input.Reason = reasonIndependent
		}
		input.Role = inventory.InputEntry
	}
	return entries
}

// cyclicEntry walks declaring parents until it reaches the rootless cycle.
// Choosing a descendant merely because its path sorts first would miss siblings.
func (plan *workspacePlan) cyclicEntry(name string, covered map[string]bool) string {
	var chain []string
	positions := map[string]int{}
	for {
		if position, exists := positions[name]; exists {
			cycle := slices.Clone(chain[position:])
			slices.Sort(cycle)
			return cycle[0]
		}
		positions[name] = len(chain)
		chain = append(chain, name)
		owners := slices.Clone(plan.inputs[name].Owners)
		slices.Sort(owners)
		for _, owner := range owners {
			if !covered[owner] {
				name = owner
				break
			}
		}
	}
}

func (plan *workspacePlan) cover(entry string, covered map[string]bool) {
	queue := []string{entry}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if covered[name] {
			continue
		}
		covered[name] = true
		queue = append(queue, plan.children[name]...)
	}
}
