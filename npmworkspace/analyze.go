package npmworkspace

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/winezer0/scago/inventory"
)

// Analyze opens an explicitly supplied native directory, delegates to Resolve,
// and closes its own root before returning. Empty Options.Root selects ".";
// otherwise it narrows the directory using the same relative-root rules as Resolve.
// An empty directory is invalid, rather than an implicit working-directory scan.
// The directory must remain stable during analysis: OpenRoot confines access,
// but does not create an immutable snapshot or permit arbitrary blocking I/O to
// be interrupted. No installation, command execution or host discovery occurs.
// Errors, including cleanup failures, accompany a validated partial/failed Result
// without dropping known facts. Use Resolve for a caller-owned filesystem.
func Analyze(ctx context.Context, directory string, options Options) (inventory.Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return failure(err)
	}
	if directory == "" {
		return failure(ErrInput)
	}
	if options.Root == "" {
		options.Root = "."
	}
	options, err := options.defaults()
	if err != nil {
		return failure(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return failure(errors.Join(ErrInput, err))
	}
	return resolveOwnedRoot(ctx, root.FS(), options, root.Close)
}

// Keep ownership separate from source selection: both entry points run Resolve,
// while only this path releases a root opened by Analyze.
func resolveOwnedRoot(ctx context.Context, sources fs.FS, options Options, closeRoot func() error) (result inventory.Result, err error) {
	defer func() {
		if closeErr := closeRoot(); closeErr != nil {
			var publishErr error
			result, publishErr = inventory.NewResult(result.Document, inventory.Execution{
				Status: result.Status, Error: closeErr, Diagnostics: result.Diagnostics,
			})
			err = errors.Join(err, closeErr, publishErr)
		}
	}()
	return Resolve(ctx, sources, options)
}
