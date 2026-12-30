package mavenexec

import (
	"context"
	"errors"

	"github.com/winezer0/processkit/processrunner"
)

type inspectionResult struct {
	processrunner.Result
	metadataIncomplete bool
}

// Both goals share the same owned workspace, settings, environment and total
// command deadline. A failed second observation never replaces selected facts.
func (workspace *commandWorkspace) inspect(ctx context.Context, options Options, entry, suffix string) (inspectionResult, error) {
	selected, selectedErr := workspace.command(ctx, options, commandInspection{entry: entry, suffix: suffix})
	if ctx.Err() != nil {
		return inspectionResult{selected.Result, incompleteNativeMetadata(selected)}, errors.Join(selectedErr, ctx.Err())
	}
	paths, pathsErr := workspace.command(ctx, options, commandInspection{entry: entry, suffix: suffix, paths: true})
	incomplete := incompleteNativeMetadata(selected) || incompleteNativeMetadata(paths)
	if selectedErr == nil && selected.State == processrunner.StateSuccess && selected.ExitCode == 0 {
		return inspectionResult{paths.Result, incomplete}, pathsErr
	}
	return inspectionResult{selected.Result, incomplete}, errors.Join(selectedErr, pathsErr)
}
