// Package npmlock reads explicit npm package-lock v1/v2/v3 snapshots.
package npmlock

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
	ContextInstallPath  = npmgraph.ContextInstallPath
)

var (
	ErrInput   = npmgraph.ErrInput
	ErrLimit   = npmgraph.ErrLimit
	ErrVersion = npmgraph.ErrVersion
)

// Options selects one explicit root-relative lockfile; zero limits use defaults.
type Options struct {
	Path                                string
	MaxBytes, MaxPackages, MaxRelations int
}

// Resolve reads exactly one explicit lockfile, with no installation or host discovery.
// The caller owns and confines the stable snapshot. Partial results retain known facts.
func Resolve(ctx context.Context, sources fs.FS, options Options) (inventory.Result, error) {
	return npmgraph.Resolve(ctx, sources, npmgraph.Options(options))
}
