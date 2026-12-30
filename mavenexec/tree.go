// Package mavenexec owns explicit Maven command observations. Native output is
// mapped to inventory without borrowing static hypotheses or declaration facts.
package mavenexec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
)

const (
	dependencyTreePlugin = "org.apache.maven.plugins:maven-dependency-plugin:3.9.0:tree"
	treeGroupField       = "groupId"
	treeArtifactField    = "artifactId"
	treeVersionField     = "version"
	treeTypeField        = "type"
	treeClassifierField  = "classifier"
	treeScopeField       = "scope"
	treeOptionalField    = "optional"
	treeChildrenField    = "children"
	treeReference        = "tree:%d"
	treeChildReference   = "%s/children/%d"
	treeMalformed        = "mvn_command_tree_invalid"
	treeMalformedText    = "Maven command tree contains invalid or unmodelled records; retained facts do not establish complete coverage."
	treeLimited          = "mvn_command_tree_limit"
	treeLimitedText      = "Maven command tree input or graph limit reached; additional dependencies remain unknown."
	treeEmpty            = "mvn_command_tree_empty"
	treeEmptyText        = "Maven command produced no dependency tree; successful execution alone does not establish coverage."
	invalidTreeOptions   = "invalid Maven command tree options"
	defaultTreeBytes     = 64 << 20
	defaultTreeDepth     = 256
)

var errTreeSyntax = errors.New(treeMalformedText)
var errTreeLimit = errors.New(treeLimitedText)

type treeOptions struct {
	Origin         inventory.Origin
	Entry          string
	Module         string
	Limits         inventory.Limits
	MaxBytes       int64
	MaxDepth       int
	EvidencePath   string
	EvidenceSHA256 string
}

type treeRecord struct {
	artifact            maven.Artifact
	scope               string
	optional            *bool
	parent, tree, depth int
	reference           string
	invalid             bool
}

type treeReader struct {
	ctx     context.Context
	decoder *json.Decoder
	options treeOptions
	records []treeRecord
	trees   int
}

// The plugin appends independent JSON objects for reactor projects. Read tokens
// in one pass, bounding nesting before descending and retaining prior records if
// a later module is truncated. No line-oriented log or artifactId-only guessing.
func readDependencyTrees(ctx context.Context, input io.Reader, options treeOptions) (inventory.Document, error) {
	if input == nil || options.MaxBytes < 0 || options.MaxDepth < 0 || options.Limits.Nodes < 0 || options.Limits.Components < 0 || options.Limits.Edges < 0 {
		return inventory.Document{}, fmt.Errorf(invalidTreeOptions)
	}
	if options.MaxBytes == 0 {
		options.MaxBytes = defaultTreeBytes
	}
	if options.MaxDepth == 0 {
		options.MaxDepth = defaultTreeDepth
	}
	options.Limits = options.Limits.Defaults()
	// Do not allow caller input to turn the recursive decoder into an unbounded
	// call stack. Deeper native trees remain explicitly partial.
	options.MaxDepth = min(options.MaxDepth, defaultTreeDepth)
	input = treeContextReader{ctx: ctx, input: input}
	limited := &io.LimitedReader{R: input, N: options.MaxBytes}
	reader := treeReader{ctx: ctx, decoder: json.NewDecoder(limited), options: options}
	err := reader.read()
	if ctx.Err() != nil {
		return inventory.Document{}, ctx.Err()
	}
	document := reader.document()
	if limited.N == 0 {
		var probe [1]byte
		n, probeErr := io.ReadFull(input, probe[:])
		if n > 0 || probeErr != nil && probeErr != io.EOF {
			err = errTreeLimit
		}
	}
	if ctx.Err() != nil {
		return inventory.Document{}, ctx.Err()
	}
	if errors.Is(err, errTreeLimit) {
		document.Diagnostics = append(document.Diagnostics, treeDiagnostic(treeLimited, treeLimitedText, options.Entry))
	} else if err != nil {
		document.Diagnostics = append(document.Diagnostics, treeDiagnostic(treeMalformed, treeMalformedText, options.Entry))
	}
	if len(document.Nodes) == 0 {
		document.Diagnostics = append(document.Diagnostics, treeDiagnostic(treeEmpty, treeEmptyText, options.Entry))
	}
	return document, nil
}

func (reader *treeReader) read() error {
	for {
		if err := reader.ctx.Err(); err != nil {
			return err
		}
		token, err := reader.decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if token != json.Delim('{') {
			return errTreeSyntax
		}
		index := reader.trees
		reader.trees++
		if err = reader.node(treeRecord{parent: -1, tree: index, reference: fmt.Sprintf(treeReference, index)}); err != nil {
			return err
		}
	}
}

func (reader *treeReader) node(record treeRecord) error {
	if err := reader.ctx.Err(); err != nil {
		return err
	}
	if record.depth > reader.options.MaxDepth || len(reader.records) >= reader.options.Limits.Nodes {
		return errTreeLimit
	}
	index := len(reader.records)
	reader.records = append(reader.records, record)
	seen := map[string]bool{}
	for reader.decoder.More() {
		token, err := reader.decoder.Token()
		if err != nil {
			return err
		}
		name, ok := token.(string)
		if !ok {
			return errTreeSyntax
		}
		if seen[name] {
			reader.invalidateField(index, name)
			return errTreeSyntax
		}
		seen[name] = true
		if err = reader.field(index, name); err != nil {
			return err
		}
	}
	token, err := reader.decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('}') {
		return errTreeSyntax
	}
	return nil
}

func (reader *treeReader) field(index int, name string) error {
	if name == treeChildrenField {
		return reader.children(index)
	}
	var value string
	if err := reader.decoder.Decode(&value); err != nil {
		return err
	}
	// Do not retain pointers into records: children may grow the backing slice.
	record := &reader.records[index]
	switch name {
	case treeGroupField:
		record.artifact.Group = value
	case treeArtifactField:
		record.artifact.Name = value
	case treeVersionField:
		record.artifact.Version = value
	case treeTypeField:
		record.artifact.Type = value
	case treeClassifierField:
		record.artifact.Classifier = value
	case treeScopeField:
		record.scope = value
	case treeOptionalField:
		if value != "true" && value != "false" {
			record.invalid = true
			return nil
		}
		optional := value == "true"
		record.optional = &optional
	default:
		record.invalid = true
	}
	return nil
}

func (reader *treeReader) children(parent int) error {
	token, err := reader.decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('[') {
		return errTreeSyntax
	}
	owner := reader.records[parent]
	index := 0
	for reader.decoder.More() {
		token, err = reader.decoder.Token()
		if err != nil {
			return err
		}
		if token != json.Delim('{') {
			return errTreeSyntax
		}
		record := treeRecord{parent: parent, tree: owner.tree, depth: owner.depth + 1, reference: fmt.Sprintf(treeChildReference, owner.reference, index)}
		if err = reader.node(record); err != nil {
			return err
		}
		index++
	}
	token, err = reader.decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim(']') {
		return errTreeSyntax
	}
	return nil
}

func treeDiagnostic(code, message, entry string) inventory.Diagnostic {
	return inventory.Diagnostic{Code: code, Message: message, POM: entry, Ecosystem: maven.Ecosystem, Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete}
}

type treeContextReader struct {
	ctx   context.Context
	input io.Reader
}

func (reader treeContextReader) Read(output []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	return reader.input.Read(output)
}

func (reader *treeReader) invalidateField(index int, name string) {
	record := &reader.records[index]
	record.invalid = true
	switch name {
	case treeGroupField:
		record.artifact.Group = ""
	case treeArtifactField:
		record.artifact.Name = ""
	case treeVersionField:
		record.artifact.Version = ""
	case treeTypeField:
		record.artifact.Type = ""
	case treeClassifierField:
		record.artifact.Classifier = ""
	case treeScopeField:
		record.scope = ""
	case treeOptionalField:
		record.optional = nil
	}
}
