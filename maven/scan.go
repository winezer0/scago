package maven

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"strings"

	packageurl "github.com/package-url/packageurl-go"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit"
)

const (
	AnalyzerID                  = "scago"
	Ecosystem                   = "Maven"
	DefaultPath                 = "pom.xml"
	diagnosticDeclarationsOnly  = "mvn_declarations_only"
	diagnosticUnsupportedModel  = "mvn_effective_model_not_implemented"
	diagnosticUnknownCoordinate = "mvn_coordinate_unresolved"
	declarationsOnlyMessage     = "Only direct declarations were read; artifact metadata, transitive dependencies and mediation were not resolved."
	unsupportedModelMessage     = "This source requires effective-model capabilities not implemented in the initial declaration scanner."
	unknownCoordinateMessage    = "The declaration does not establish a complete concrete Maven identity."
)

// Scan projects one POM into the shared inventory. It performs no network or
// filesystem access, interpolation, build, metadata lookup or version mediation.
// Dependencies are versionless components with original declarations; even exact
// syntax never becomes an actual Version. Dependency declarations have partial
// coverage; a simple empty POM can be complete within the declaration scope.
// Invalid XML, cancellation or invalid evidence paths return no result.
func Scan(ctx context.Context, data []byte, options Options) (inventory.Result, error) {
	pom, err := Parse(ctx, data, options)
	if err != nil {
		return inventory.Result{}, err
	}
	options, err = sourceOptions(data, options)
	if err != nil {
		return inventory.Result{}, err
	}
	if text(pom.ArtifactID) == "" {
		return inventory.Result{}, fmt.Errorf("%w: project artifactId is required", ErrInvalidPOM)
	}
	reference := inventory.Reference{Kind: inventory.EvidenceManifest, InputSnapshot: options.Origin.InputSnapshot,
		Location: &inventory.Location{Path: options.Path, Snapshot: options.Origin.InputSnapshot, LineBase: -1, ColumnBase: -1}}
	root := coordinateComponent(pom.Coordinate, options.Origin, reference, options.Path)
	// A project's own literal version is source identity, not installed evidence.
	if literal(text(pom.Version)) {
		root.Version = text(pom.Version)
		root.PURL = purl(pom.Coordinate, root.Version, nil)
	}
	root.ID = inventory.ComponentID(root, options.Origin)
	rootNode := inventory.Occurrence(root, options.Origin, options.Path, map[string]string{"module": options.Path})
	rootNode.Project = true
	document := inventory.Document{Origin: options.Origin, Source: inventory.SourceGenerated,
		ProjectComponents: []inventory.Component{root}, Nodes: []inventory.Node{rootNode}}
	if !literal(root.Namespace) || !literal(root.Name) || !literal(text(pom.Version)) {
		document.Diagnostics = append(document.Diagnostics, diagnostic(diagnosticUnknownCoordinate, unknownCoordinateMessage, options.Path))
	}
	if unsupported(pom) {
		document.Diagnostics = append(document.Diagnostics, diagnostic(diagnosticUnsupportedModel, unsupportedModelMessage, options.Path))
	}
	indexes := map[string]int{}
	for index, dependency := range pom.Dependencies {
		if err := ctx.Err(); err != nil {
			return inventory.Result{}, err
		}
		appendDependency(&document, dependency, index, reference, options, indexes)
	}
	for i := range document.Components {
		component := &document.Components[i]
		for _, declaration := range component.Declarations {
			if declaration.Version != component.DeclaredVersion {
				component.DeclaredVersion, component.VersionSource = "", ""
				break
			}
		}
	}
	if len(pom.Dependencies) > 0 {
		document.Diagnostics = append(document.Diagnostics, diagnostic(diagnosticDeclarationsOnly, declarationsOnlyMessage, options.Path))
	}
	return inventory.NewResult(document, inventory.Execution{Status: inventory.StatusComplete})
}

func sourceOptions(data []byte, options Options) (Options, error) {
	if options.Path == "" {
		options.Path = DefaultPath
	}
	options.Path = path.Clean(strings.ReplaceAll(options.Path, "\\", "/"))
	if options.Path == "." || path.IsAbs(options.Path) || options.Path == ".." || strings.HasPrefix(options.Path, "../") || strings.Contains(options.Path, ":") {
		return options, fmt.Errorf("source path must remain inside its snapshot")
	}
	if options.Origin.Kind == "" {
		options.Origin.Kind = inventory.OriginAnalyzer
	}
	if options.Origin.AnalyzerID == "" {
		options.Origin.AnalyzerID = AnalyzerID
	}
	if options.Origin.InputSnapshot == "" {
		digest := sha256.Sum256(data)
		options.Origin.InputSnapshot = hex.EncodeToString(digest[:])
	}
	return options, nil
}

func appendDependency(document *inventory.Document, dependency Dependency, index int, reference inventory.Reference, options Options, indexes map[string]int) {
	ref := fmt.Sprintf("%s#dependencies/%d", options.Path, index)
	component := coordinateComponent(dependency.Coordinate, options.Origin, reference, ref)
	component.Direct = true
	component.DeclaredVersion = text(dependency.Version)
	component.PURL = purl(dependency.Coordinate, "", qualifiers(dependency))
	request, err := versionaudit.ParseDeclaration(versionaudit.Declaration{Ecosystem: Ecosystem, Constraint: component.DeclaredVersion})
	if err == nil && request.Exact != "" && literal(component.DeclaredVersion) {
		component.VersionSource = inventory.VersionSourceDeclaredExact
	}
	component.ID = inventory.ComponentID(component, options.Origin)
	node := inventory.Occurrence(component, options.Origin, ref, map[string]string{"module": options.Path, "phase": "declaration"})
	declaration := inventory.Declaration{NodeID: node.ID, Version: component.DeclaredVersion, DeclaredScope: text(dependency.Scope), Evidence: []inventory.Reference{reference}}
	if dependency.Optional.Present {
		switch text(dependency.Optional) {
		case "true":
			value := true
			declaration.Optional = &value
		case "false":
			value := false
			declaration.Optional = &value
		}
	}
	for _, exclusion := range dependency.Exclusions {
		declaration.Exclusions = append(declaration.Exclusions, text(exclusion.GroupID)+":"+text(exclusion.ArtifactID))
	}
	declaration.ID = inventory.DeclarationID(component.ID, declaration)
	component.Declarations = []inventory.Declaration{declaration}
	if prior, exists := indexes[component.ID]; exists {
		target := &document.Components[prior]
		inventory.MergeComponentEvidence(target, component)
	} else {
		indexes[component.ID] = len(document.Components)
		document.Components = append(document.Components, component)
	}
	document.Nodes = append(document.Nodes, node)
	// The edge records a declared direct relationship, not a resolved closure.
	relation := inventory.Dependency(document.Nodes[0].ID, node.ID)
	relation.DeclarationIDs = []string{declaration.ID}
	document.Relations = append(document.Relations, relation)
	if component.PURL == "" || !literal(component.Namespace) || !literal(component.Name) || !literal(component.DeclaredVersion) {
		issue := diagnostic(diagnosticUnknownCoordinate, unknownCoordinateMessage, options.Path)
		issue.ComponentRef = component.ID
		issue.Evidence = []inventory.Reference{reference}
		document.Diagnostics = append(document.Diagnostics, issue)
	}
}

func coordinateComponent(coordinate Coordinate, origin inventory.Origin, reference inventory.Reference, ref string) inventory.Component {
	component := inventory.Component{BOMRef: ref, Name: text(coordinate.ArtifactID), Namespace: text(coordinate.GroupID), Ecosystem: Ecosystem,
		PURL: purl(coordinate, "", nil), Evidence: []inventory.Reference{reference}}
	component.ID = inventory.ComponentID(component, origin)
	return component
}

func qualifiers(dependency Dependency) packageurl.Qualifiers {
	values := map[string]string{}
	if text(dependency.Type) != "" {
		values["type"] = text(dependency.Type)
	}
	if text(dependency.Classifier) != "" {
		values["classifier"] = text(dependency.Classifier)
	}
	return packageurl.QualifiersFromMap(values)
}

func purl(coordinate Coordinate, version string, qualifiers packageurl.Qualifiers) string {
	group, artifact := text(coordinate.GroupID), text(coordinate.ArtifactID)
	if group == "" || artifact == "" {
		return ""
	}
	return packageurl.NewPackageURL(packageurl.TypeMaven, group, artifact, version, qualifiers, "").ToString()
}

func text(field Field) string { return strings.TrimSpace(field.Value) }

func literal(value string) bool { return value != "" && !strings.Contains(value, "${") }

func unsupported(pom POM) bool {
	if pom.Parent != nil || pom.Properties != nil || len(pom.Managed) > 0 || len(pom.Profiles) > 0 || len(pom.Modules) > 0 || text(pom.ModelVersion) != "4.0.0" {
		return true
	}
	for _, element := range pom.Additional {
		switch element.XMLName.Local {
		case "name", "description", "url", "inceptionYear", "licenses", "organization", "developers", "contributors", "mailingLists", "scm", "issueManagement", "ciManagement":
		default:
			return true
		}
	}
	return false
}

func diagnostic(code, message, source string) inventory.Diagnostic {
	return inventory.Diagnostic{Code: code, Message: message, Ecosystem: Ecosystem, POM: source,
		Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete, Severity: inventory.DiagnosticSeverityWarning}
}
