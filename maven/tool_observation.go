package maven

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/winezer0/scago/inventory"
)

const invalidToolObservation = "Maven tool observations require an owned document with matching origin and an entry path"

// ObserveTools appends source-observed Wrapper tools to an existing native graph,
// reusing Resolve's reader, identity rules, evidence and tool-purpose attachment.
// It mutates the caller-owned document; other facts and resolution mode remain
// unchanged. Only roots whose module equals options.Path receive tools. Sources
// remain caller-owned, and no Wrapper URL is downloaded or executed. The existing
// document's resolution limits bound cumulative graph additions. Missing Wrapper
// files add nothing; incomplete identities add diagnostics. Invalid configuration
// and cancellation return errors; callers must discard the mutable draft then.
func ObserveTools(ctx context.Context, sources fs.FS, document *inventory.Document, options Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if sources == nil || document == nil || options.MaxBytes < 0 || options.MaxDepth < 0 {
		return fmt.Errorf(invalidToolObservation)
	}
	if options.Origin == (inventory.Origin{}) {
		options.Origin = document.Origin
	}
	if options.Origin != document.Origin || document.Origin == (inventory.Origin{}) {
		return fmt.Errorf(invalidToolObservation)
	}
	options, err := sourceOptions(nil, options)
	if err != nil {
		return err
	}
	// A native producer may not know a task-wide snapshot. Path validation must
	// not fabricate one or rebind its already-established graph identities.
	options.Origin = document.Origin
	limits := inventory.Limits{}.Defaults()
	if document.Resolution != nil {
		limits = document.Resolution.Limits.Defaults()
	}
	shared := newProjectSources(sources, ResolveOptions{Options: options, Limits: limits, MetadataLimits: inventory.MavenMetadataLimits{}.Defaults()})
	defer shared.release()
	shared.budget.nodes, shared.budget.edges = len(document.Nodes), len(document.Relations)
	for _, node := range document.Nodes {
		shared.budget.components[node.ComponentID]++
	}
	input := shared.readWrapper(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	shared.appendWrapper(document, input)
	return nil
}
