package maven

import (
	"context"
	"fmt"
	"io/fs"
	"slices"

	"github.com/winezer0/scago/inventory"
)

// WorkspaceDiscovery describes structural ownership, not active module selection
// or resolved dependencies. Inputs owned by inactive profiles are not independent
// entries. Unknown boundaries retain candidates with coverage diagnostics.
type WorkspaceDiscovery struct {
	Origin      inventory.Origin
	Entries     []string
	Inputs      []inventory.AnalysisInput
	Diagnostics []inventory.Diagnostic
	Complete    bool
}

// DiscoverWorkspace reuses Resolve's POM discovery, interpolation and structural
// ownership rules without resolving dependency graphs. Path must be empty or ".".
// files and callbacks remain caller-owned; returned collections are independent.
// Parent metadata may be read to establish module paths, but BOMs and dependency
// descriptors are not resolved. Invalid configuration/cancellation returns errors.
func DiscoverWorkspace(ctx context.Context, files fs.FS, options ResolveOptions) (WorkspaceDiscovery, error) {
	if files == nil {
		return WorkspaceDiscovery{}, fmt.Errorf(sourceRequired)
	}
	if err := ctx.Err(); err != nil {
		return WorkspaceDiscovery{}, err
	}
	prepared, err := prepareWorkspace(ctx, files, options)
	if err != nil {
		return WorkspaceDiscovery{}, err
	}
	defer prepared.plan.sources.release()
	plan := prepared.plan
	result := WorkspaceDiscovery{Origin: prepared.options.Origin, Entries: slices.Clone(prepared.entries), Complete: plan.analysis.DiscoveryComplete}
	result.Diagnostics = append(result.Diagnostics, plan.diagnostics...)
	for _, name := range plan.names() {
		input := *plan.inputs[name]
		input.Owners = slices.Clone(input.Owners)
		slices.Sort(input.Owners)
		result.Inputs = append(result.Inputs, input)
		result.Diagnostics = append(result.Diagnostics, plan.inputIssues[name]...)
	}
	result.Diagnostics = inventory.NormalizeDiagnostics(result.Diagnostics)
	result.Complete = result.Complete && !hasIncompleteDiagnostic(result.Diagnostics)
	return result, nil
}
