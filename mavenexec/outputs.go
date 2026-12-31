package mavenexec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/winezer0/scago/inventory"
)

type observationOptions struct {
	options       Options
	entry, suffix string
	origin        inventory.Origin
	limits        inventory.Limits
}

const nativeReactorInvalidCode = "mvn_command_reactor_invalid"
const nativeReactorInvalidText = "The selected native reactor could not be verified from effective POM output."
const nativeTreeUnexpectedCode = "mvn_command_tree_unexpected"
const nativeTreeUnexpectedText = "A native dependency tree did not establish exactly one unique selected reactor member."
const nativeTreeMissingCode = "mvn_command_tree_missing"
const nativeTreeMissingText = "Selected native reactor members have no verified dependency tree."
const nativeFilterCode = "mvn_command_filter_active"
const nativeFilterText = "Native plugin configuration filters, skips or changes dependency-tree collection."
const nativeTreeReadCode = "mvn_command_tree_read_failed"
const nativeTreeReadText = "A native dependency tree could not be read completely; confirmed output was retained."

func (workspace *commandWorkspace) observe(ctx context.Context, observation observationOptions) (inventory.Document, []string, bool, error) {
	document := inventory.Document{Origin: observation.origin, Source: inventory.SourceGenerated}
	root, err := os.OpenRoot(workspace.root)
	if err != nil {
		return document, nil, false, fmt.Errorf(nativePreparationFailed)
	}
	defer root.Close()
	projectRoot, err := os.OpenRoot(workspace.project)
	if err != nil {
		return document, nil, false, fmt.Errorf(nativePreparationFailed)
	}
	defer projectRoot.Close()
	effective, effectiveErr := readCommandFile(root, observation.suffix+effectiveFileSuffix, maximumEffectiveBytes)
	models, modelErr := readEffectiveProjects(ctx, effective)
	complete := effectiveErr == nil && modelErr == nil
	if !complete {
		document.Diagnostics = append(document.Diagnostics, treeDiagnostic(nativeReactorInvalidCode, nativeReactorInvalidText, observation.entry))
	}
	expected := map[string]effectiveProjectModel{}
	for _, model := range models {
		expected[model.key()] = model
		complete = complete && model.unfiltered()
		if !model.unfiltered() {
			document.Diagnostics = append(document.Diagnostics, treeDiagnostic(nativeFilterCode, nativeFilterText, observation.entry))
		}
	}
	paths, walkErr := workspace.treePaths(ctx, observation.suffix)
	if walkErr != nil {
		return document, nil, false, walkErr
	}
	slices.SortStableFunc(paths, func(left, right string) int {
		if left == observation.entry+observation.suffix {
			return -1
		}
		if right == observation.entry+observation.suffix {
			return 1
		}
		return strings.Compare(left, right)
	})
	modules, observed := []string{}, map[string]bool{}
	maximum := observation.options.MaxTreeBytes
	if maximum == 0 {
		maximum = defaultTreeBytes
	}
	for _, name := range paths {
		if err := ctx.Err(); err != nil {
			return document, nil, false, err
		}
		module := strings.TrimSuffix(name, observation.suffix)
		if workspace.sources[module] == "" {
			complete = false
			continue
		}
		limits := remainingTreeLimits(observation.limits, document)
		if limits.Nodes <= 0 || limits.Components <= 0 || limits.Edges <= 0 || maximum <= 0 {
			complete = false
			document.Diagnostics = append(document.Diagnostics, treeDiagnostic(treeLimited, treeLimitedText, observation.entry))
			break
		}
		data, err := readCommandFile(projectRoot, name, maximum)
		if err != nil {
			complete = false
			code, text := nativeTreeReadCode, nativeTreeReadText
			if errors.Is(err, errTreeLimit) {
				code, text = treeLimited, treeLimitedText
			}
			document.Diagnostics = append(document.Diagnostics, treeDiagnostic(code, text, module))
			if len(data) == 0 {
				continue
			}
		}
		parseBytes := min(int64(len(data)), maximum)
		maximum -= int64(len(data))
		tree, err := readDependencyTrees(ctx, bytes.NewReader(data), treeOptions{Origin: observation.origin, Entry: observation.entry, Module: module, Limits: limits, MaxBytes: parseBytes, MaxDepth: observation.options.MaxTreeDepth,
			EvidencePath: filepath.ToSlash(filepath.Join(treeEvidenceDirectory, observation.entry, module, treeSelectedEvidence)), EvidenceSHA256: nativeDigest(data)})
		if err != nil {
			return document, nil, false, err
		}
		pathObservation := observation
		pathObservation.limits = limits
		tree, consumed, err := readPairedPaths(ctx, projectRoot, tree, nativePathInput{name: name, module: module, maximum: maximum, observation: pathObservation})
		if err != nil {
			return document, nil, false, err
		}
		maximum -= consumed
		appendNativeDocument(&document, tree)
		if len(tree.Graphs) > 0 {
			modules = append(modules, module)
		}
		if !recordObservedTree(tree, expected, observed) {
			complete = false
			document.Diagnostics = append(document.Diagnostics, treeDiagnostic(nativeTreeUnexpectedCode, nativeTreeUnexpectedText, module))
		}
	}
	if len(expected) != len(observed) {
		complete = false
		document.Diagnostics = append(document.Diagnostics, treeDiagnostic(nativeTreeMissingCode, nativeTreeMissingText, observation.entry))
	}
	slices.Sort(modules)
	return document, modules, complete, nil
}

func recordObservedTree(tree inventory.Document, expected map[string]effectiveProjectModel, observed map[string]bool) bool {
	if len(tree.ProjectComponents) != 1 || len(tree.Graphs) != 1 {
		return false
	}
	project := tree.ProjectComponents[0]
	key := project.Namespace + "\x00" + project.Name + "\x00" + project.Version
	_, exists := expected[key]
	if !exists || observed[key] {
		return false
	}
	observed[key] = true
	return !slices.ContainsFunc(tree.Diagnostics, func(diagnostic inventory.Diagnostic) bool { return diagnostic.Incomplete() })
}

func (workspace *commandWorkspace) treePaths(ctx context.Context, suffix string) ([]string, error) {
	root, err := os.OpenRoot(workspace.project)
	if err != nil {
		return nil, fmt.Errorf(nativePreparationFailed)
	}
	defer root.Close()
	var paths []string
	err = fs.WalkDir(root.FS(), ".", func(name string, item fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return fmt.Errorf(nativePreparationFailed)
		}
		if item.Type().IsRegular() && strings.HasSuffix(name, suffix) {
			paths = append(paths, name)
		}
		return nil
	})
	slices.Sort(paths)
	return paths, err
}

func remainingTreeLimits(limits inventory.Limits, document inventory.Document) inventory.Limits {
	identities := map[string]bool{}
	for _, component := range append(slices.Clone(document.Components), document.ProjectComponents...) {
		identities[component.ID] = true
	}
	return inventory.Limits{Nodes: limits.Nodes - len(document.Nodes), Edges: limits.Edges - len(document.Relations), Components: limits.Components - len(identities)}
}
