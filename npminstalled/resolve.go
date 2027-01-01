// Package npminstalled observes an explicit node_modules snapshot, without
// installing dependencies or consulting the host environment.
package npminstalled

import (
	"context"
	"io/fs"

	"github.com/winezer0/scago/internal/npmgraph"
	"github.com/winezer0/scago/inventory"
)

const (
	DefaultMaxBytes     = npmgraph.DefaultMaxBytes
	DefaultMaxPackages  = npmgraph.DefaultMaxPackages
	DefaultMaxRelations = npmgraph.DefaultMaxRelations
	DefaultMaxEntries   = npmgraph.DefaultMaxEntries
	DefaultMaxLinkHops  = npmgraph.DefaultMaxLinkHops
)

var (
	ErrInput = npmgraph.ErrInput
	ErrLimit = npmgraph.ErrLimit
)

// Options selects one project manifest and its sibling node_modules. A missing
// manifest leaves installed facts observable with unknown scope and directness.
// All limits are cumulative; zero selects defaults, positive values reduce them.
type Options struct {
	Path                                                         string
	MaxBytes, MaxPackages, MaxRelations, MaxEntries, MaxLinkHops int
}

// Resolve requires fs.ReadLinkFS to check intermediate and final links. Use
// os.Root.FS for a native snapshot and keep it stable throughout the analysis.
// Only snapshot-relative links are followed. Unverifiable installations are
// coverage gaps; limits/cancellation also return errors with accumulated facts.
func Resolve(ctx context.Context, sources fs.FS, options Options) (inventory.Result, error) {
	return npmgraph.ResolveInstalled(ctx, sources, npmgraph.InstalledOptions(options))
}
