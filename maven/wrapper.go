package maven

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/magiconair/properties"
	"github.com/winezer0/scago/inventory"
)

const (
	wrapperManifest           = "wrapper/maven-wrapper.properties"
	wrapperURLKey             = "wrapperUrl"
	wrapperVersionKey         = "wrapperVersion"
	wrapperGroup              = "org.apache.maven.wrapper"
	wrapperArtifact           = "maven-wrapper"
	wrapperDistribution       = "maven-wrapper-distribution"
	diagnosticWrapperIdentity = "mvn_wrapper_identity_unknown"
	wrapperIdentityMessage    = "Maven Wrapper inputs do not identify a concrete wrapper artifact version; the tool is retained with incomplete identity."
	wrapperAmbiguousMessage   = "Maven Wrapper archive metadata is inconsistent or incomplete; observed tool identities are retained without assuming a unique version."
	wrapperVersionPattern     = `^[0-9][A-Za-z0-9_.-]*$`
)

var wrapperVersionLiteral = regexp.MustCompile(wrapperVersionPattern)

type wrapperInput struct {
	issue      string
	components []inventory.Component
	reference  inventory.Reference
}

// readWrapper shares the entry's nearest .mvn boundary with core-extension
// discovery. It reads bounded bytes only; URLs are declarations, never executed
// or downloaded, and property expansion cannot read environment variables.
func (sources *projectSources) readWrapper(ctx context.Context) *wrapperInput {
	mvn, err := sources.mavenDirectory(ctx)
	if mvn == "" {
		return nil
	}
	filename := path.Join(mvn, wrapperManifest)
	if err != nil {
		return unknownWrapper(filename, sources.options.Origin)
	}
	if tool, exists := sources.readWrapperJar(ctx, mvn); exists {
		return tool
	}
	data, err := readSnapshot(ctx, sources.fs, filename, sources.options.MaxBytes, sources.budget.metadata)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return unknownWrapper(filename, sources.options.Origin)
	}
	if err := sources.budget.metadata.retain(fileModelPrefix+filename, filename, int64(len(data))); err != nil {
		return unknownWrapper(filename, sources.options.Origin)
	}
	digest := sha256.Sum256(data)
	input := &wrapperInput{reference: sourceReference(filename, hex.EncodeToString(digest[:]), sources.options.Origin)}
	loader := properties.Loader{Encoding: properties.ISO_8859_1, DisableExpansion: true}
	values, err := loader.LoadBytes(data)
	if err != nil {
		input.components = []inventory.Component{wrapperComponent(wrapperArtifact, "", input.reference)}
		return input
	}
	if raw, ok := values.Get(wrapperURLKey); ok {
		version := wrapperURLVersion(raw)
		ref := input.reference
		ref.NodeID = wrapperURLKey
		input.components = append(input.components, wrapperComponent(wrapperArtifact, version, ref))
	}
	if raw, ok := values.Get(wrapperVersionKey); ok {
		version := strings.TrimSpace(raw)
		if !wrapperVersionLiteral.MatchString(version) {
			version = ""
		}
		ref := input.reference
		ref.NodeID = wrapperVersionKey
		input.components = append(input.components, wrapperComponent(wrapperDistribution, version, ref))
	}
	if len(input.components) == 0 {
		input.components = []inventory.Component{wrapperComponent(wrapperArtifact, "", input.reference)}
	}
	return input
}

func unknownWrapper(filename string, origin inventory.Origin) *wrapperInput {
	ref := sourceReference(filename, "", origin)
	return &wrapperInput{reference: ref, components: []inventory.Component{wrapperComponent(wrapperArtifact, "", ref)}}
}

func wrapperComponent(artifact, version string, ref inventory.Reference) inventory.Component {
	result := inventory.Component{Name: artifact, Namespace: wrapperGroup, Version: version, Ecosystem: Ecosystem, Direct: true, Evidence: []inventory.Reference{ref}}
	if version != "" {
		result.PURL = purl(Coordinate{GroupID: Field{Value: wrapperGroup}, ArtifactID: Field{Value: artifact}}, version, nil)
		result.DeclaredVersion = version
		result.VersionSource = inventory.VersionSourceDeclaredExact
	} else {
		// Unknown inputs can refer to either Apache or legacy Takari wrappers.
		result.Namespace = ""
		result.IdentityStatus = inventory.IdentityIncomplete
	}
	return result
}

// wrapperURLVersion accepts a declared Maven coordinate path. A Maven runtime
// distribution URL or arbitrary filename cannot establish the wrapper version.
func wrapperURLVersion(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.Scheme != "https" && parsed.Scheme != "http" {
		return ""
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 7 {
		return ""
	}
	at := len(parts) - 7
	if strings.Join(parts[at:at+5], "/") != strings.ReplaceAll(wrapperGroup, ".", "/")+"/"+wrapperArtifact {
		return ""
	}
	version := parts[at+5]
	if !wrapperVersionLiteral.MatchString(version) || parts[at+6] != wrapperArtifact+"-"+version+".jar" {
		return ""
	}
	return version
}

// appendWrapper adds entry-scoped tool occurrences without inventing POM
// dependencies or letting tools participate in dependency version mediation.
func (sources *projectSources) appendWrapper(document *inventory.Document, input *wrapperInput) *graphAllocation {
	if input == nil {
		return nil
	}
	allocation := sources.budget.graph()
	roots := append([]inventory.Node(nil), document.Nodes...)
	for _, root := range roots {
		if !root.Project || root.Context[contextModule] != sources.options.Path {
			continue
		}
		for _, component := range input.components {
			component.ID = inventory.ComponentID(component, sources.options.Origin)
			if !allocation.node(component.ID, true) {
				document.Diagnostics = append(document.Diagnostics, budgetDiagnostic(input.reference.Location.Path))
				return allocation
			}
			node := inventory.Occurrence(component, sources.options.Origin, input.reference.Location.Path+"#"+component.Name, root.Context)
			node.Purpose = inventory.PurposeBuildTool
			node.GraphID = root.GraphID
			node.Directness = inventory.DirectnessDirect
			declaration := inventory.Declaration{NodeID: node.ID, Version: component.Version, Evidence: component.Evidence, Context: root.Context}
			declaration.ID = inventory.DeclarationID(component.ID, declaration)
			component.Declarations = []inventory.Declaration{declaration}
			edge := inventory.Dependency(root.ID, node.ID)
			edge.DeclarationIDs = []string{declaration.ID}
			document.Components = append(document.Components, component)
			document.Nodes = append(document.Nodes, node)
			document.Relations = append(document.Relations, edge)
			if component.Version == "" || input.issue != "" {
				code := input.issue
				if code == "" {
					code = diagnosticWrapperIdentity
				}
				message := wrapperIdentityMessage
				if code == wrapperMetadataAmbiguous {
					message = wrapperAmbiguousMessage
				}
				issue := diagnostic(code, message, input.reference.Location.Path)
				issue.Context = root.Context
				issue.Evidence = component.Evidence
				issue.AttributionComplete = true
				issue.Occurrences = []inventory.DiagnosticOccurrence{{NodeRef: node.ID, ComponentRef: component.ID, Module: root.Context[contextModule], Evidence: component.Evidence}}
				document.Diagnostics = append(document.Diagnostics, issue)
			}
		}
	}
	return allocation
}
