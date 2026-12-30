package mavenexec

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/winezer0/scago/inventory"
)

type nativePathInput struct {
	name, module string
	maximum      int64
	observation  observationOptions
}

func readPairedPaths(ctx context.Context, root *os.Root, selected inventory.Document, input nativePathInput) (inventory.Document, int64, error) {
	if input.maximum <= 0 {
		selected.Diagnostics = append(selected.Diagnostics, treeDiagnostic(treeLimited, treeLimitedText, input.module))
		return unlocatedNativeSelection(selected), 0, nil
	}
	data, readErr := readCommandFile(root, filepath.ToSlash(filepath.Join(projectDirectory, filepath.FromSlash(input.name+pathsFileSuffix))), input.maximum)
	if readErr != nil {
		code, text := nativeTreeReadCode, nativeTreeReadText
		if errors.Is(readErr, errTreeLimit) {
			code, text = treeLimited, treeLimitedText
		}
		selected.Diagnostics = append(selected.Diagnostics, treeDiagnostic(code, text, input.module))
		return unlocatedNativeSelection(selected), int64(len(data)), nil
	}
	observation := input.observation
	detailed, err := readDependencyTrees(ctx, bytes.NewReader(data), treeOptions{Origin: observation.origin, Entry: observation.entry, Module: input.module,
		Limits: observation.limits, MaxBytes: int64(len(data)), MaxDepth: observation.options.MaxTreeDepth,
		EvidencePath: filepath.ToSlash(filepath.Join(treeEvidenceDirectory, observation.entry, input.module, treePathsEvidence)), EvidenceSHA256: nativeDigest(data)})
	if err != nil {
		return inventory.Document{}, int64(len(data)), err
	}
	if len(data) == 0 {
		detailed.Diagnostics = append(detailed.Diagnostics, treeDiagnostic(treeEmpty, treeEmptyText, input.module))
	}
	return reconcileNativeTrees(selected, detailed), int64(len(data)), nil
}
