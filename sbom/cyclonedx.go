package sbom

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"github.com/winezer0/scago/inventory"
	"strings"

	packageurl "github.com/package-url/packageurl-go"
)

type cdxJSON struct {
	Metadata struct {
		Timestamp string          `json:"timestamp"`
		Component *cdxComponent   `json:"component"`
		Tools     json.RawMessage `json:"tools"`
	} `json:"metadata"`
	Components   []cdxComponent      `json:"components"`
	Dependencies []cdxDependency     `json:"dependencies"`
	Properties   []cycloneDXProperty `json:"properties"`
}

type cdxDependency struct {
	Ref       string   `json:"ref"`
	DependsOn []string `json:"dependsOn"`
}

type cdxComponent struct {
	Evidence   *cdxEvidence        `json:"evidence"`
	Properties []cycloneDXProperty `json:"properties"`
	BOMRef     string              `json:"bom-ref"`
	Type       string              `json:"type"`
	Name       string              `json:"name"`
	Group      string              `json:"group"`
	Version    string              `json:"version"`
	PURL       string              `json:"purl"`
	Scope      string              `json:"scope"`
	Components []cdxComponent      `json:"components"`
}

func parseCycloneDXJSON(data []byte) (Document, error) {
	var input cdxJSON
	if err := json.Unmarshal(data, &input); err != nil {
		return Document{}, err
	}
	doc := Document{Format: FormatCycloneDXJSON, CreatedAt: parseTime(input.Metadata.Timestamp)}
	parseCycloneDXComponents(&doc, input.Metadata.Component, input.Components, input.Dependencies)
	attachDeclaredTools(&doc, input.Metadata.Tools)
	attachProducerAssertions(&doc, input.Properties)
	return doc, nil
}

// parseCycloneDXComponents collects roots, component identities, directness and normalized relationships.
func parseCycloneDXComponents(document *Document, metadata *cdxComponent, components []cdxComponent, dependencies []cdxDependency) {
	refs := make(map[string]bool)
	rootRefs := make(map[string]bool)
	aliases := make(map[string]string)
	if metadata != nil {
		collectCDXComponentRefs(*metadata, true, refs, rootRefs, aliases)
	}
	for _, component := range components {
		collectCDXComponentRefs(component, isCDXProjectRoot(component), refs, rootRefs, aliases)
	}
	for _, dependency := range dependencies {
		if dependency.Ref == "" || refs[dependency.Ref] {
			continue
		}
		root := projectRootFromReference(dependency.Ref)
		document.ProjectComponents = append(document.ProjectComponents, root)
		rootRef := ProjectComponentReference(root)
		refs[dependency.Ref], rootRefs[dependency.Ref] = true, true
		refs[rootRef], rootRefs[rootRef] = true, true
		aliases[dependency.Ref] = rootRef
	}
	edges := make([]Edge, 0)
	for _, dependency := range dependencies {
		for _, target := range dependency.DependsOn {
			edges = append(edges, Edge{
				From:         firstNonEmpty(aliases[dependency.Ref], dependency.Ref),
				To:           firstNonEmpty(aliases[target], target),
				Relationship: "depends_on",
			})
		}
	}
	// Classify original occurrences before aliasing them to package identities.
	// A consumed module may share a PURL with an independently scanned source root.
	directRefs := inferCycloneDXDirectRefs(refs, rootRefs, dependencies)
	graphKnown := len(edges) > 0
	if metadata != nil {
		appendCDXComponent(document, *metadata, false, directRefs, graphKnown, true)
	}
	for _, component := range components {
		appendCDXComponent(document, component, !graphKnown || directRefs[firstNonEmpty(component.BOMRef, component.PURL)], directRefs, graphKnown, isCDXProjectRoot(component))
	}
	document.Edges = edges
	retainCDXOccurrences(document, dependencies)
}

// projectRootFromReference creates a graph-only project node for an external CycloneDX dependency root.
func projectRootFromReference(reference string) Component {
	root := Component{BOMRef: reference, Name: reference}
	if parsed, err := packageurl.FromString(reference); err == nil {
		root.PURL = parsed.ToString()
		root.Name = parsed.Name
		root.Namespace = parsed.Namespace
		root.Version = parsed.Version
	}
	return root
}

// collectCDXComponentRefs indexes CycloneDX BOM references and PURLs before resolving relationships.
func collectCDXComponentRefs(component cdxComponent, projectRoot bool, refs, roots map[string]bool, aliases map[string]string) {
	reference := cdxComponentReference(component)
	if reference != "" {
		refs[reference] = true
		if projectRoot {
			roots[reference] = true
		}
		if component.BOMRef != "" {
			aliases[component.BOMRef] = reference
			refs[component.BOMRef] = true
			if projectRoot {
				roots[component.BOMRef] = true
			}
		}
		if component.PURL != "" {
			aliases[component.PURL] = component.PURL
			refs[component.PURL] = true
			if projectRoot {
				roots[component.PURL] = true
			}
		}
	}
	for _, child := range component.Components {
		collectCDXComponentRefs(child, isCDXProjectRoot(child), refs, roots, aliases)
	}
}

// cdxComponentReference returns the PURL or BOM reference used as a graph identity.
func cdxComponentReference(component cdxComponent) string {
	return firstNonEmpty(component.PURL, component.BOMRef)
}

// inferCycloneDXDirectRefs identifies direct dependencies from project-root and component graph edges.
func inferCycloneDXDirectRefs(componentRefs, rootRefs map[string]bool, dependencies []cdxDependency) map[string]bool {
	directRefs := make(map[string]bool)
	hasProjectEdges := false
	for _, dependency := range dependencies {
		from := dependency.Ref
		if rootRefs[from] {
			hasProjectEdges = true
			for _, target := range dependency.DependsOn {
				directRefs[target] = true
			}
		}
	}
	if hasProjectEdges {
		return directRefs
	}
	externalRootFound := false
	for _, dependency := range dependencies {
		from := dependency.Ref
		if from == "" || componentRefs[from] {
			continue
		}
		externalRootFound = true
		for _, target := range dependency.DependsOn {
			directRefs[target] = true
		}
	}
	if externalRootFound {
		return directRefs
	}
	incoming := make(map[string]bool)
	hasComponentEdges := false
	for _, dependency := range dependencies {
		from := dependency.Ref
		if componentRefs[from] {
			hasComponentEdges = true
			for _, target := range dependency.DependsOn {
				to := target
				if componentRefs[to] {
					incoming[to] = true
				}
			}
		}
	}
	if hasComponentEdges {
		for reference := range componentRefs {
			if !incoming[reference] && !rootRefs[reference] {
				directRefs[reference] = true
			}
		}
	}
	return directRefs
}

// appendCDXComponent moves normalized CycloneDX nodes into root or dependency inventory.
func appendCDXComponent(document *Document, value cdxComponent, direct bool, directRefs map[string]bool, graphKnown, projectRoot bool) {
	if value.Type == "application" || value.Type == "operating-system" || value.PURL != "" || value.Name != "" || value.BOMRef != "" {
		component := Component{
			BOMRef: value.BOMRef, PURL: cdxComponentPURL(value), Name: value.Name, Namespace: value.Group,
			Version: value.Version, Direct: direct, Scope: value.Scope,
		}
		component.Evidence = importOccurrenceEvidence(value.Evidence)
		for _, property := range value.Properties {
			if property.Name == inventory.CycloneDXPurposeProperty && (property.Value == inventory.PurposeBuildTool || property.Value == inventory.PurposeDependency) {
				component.Context = map[string]string{inventory.ContextPurpose: property.Value}
			}
		}
		if value.Scope != "" {
			declaration := inventory.Declaration{Scope: value.Scope, DeclaredScope: value.Scope}
			if value.Scope == inventory.ScopeOptional {
				optional := true
				declaration.Optional = &optional
			}
			component.Declarations = []inventory.Declaration{declaration}
		}
		if projectRoot {
			document.ProjectComponents = append(document.ProjectComponents, component)
		} else {
			document.Components = append(document.Components, component)
		}
	}
	for _, child := range value.Components {
		appendCDXComponent(document, child, graphKnown && directRefs[firstNonEmpty(child.BOMRef, child.PURL)], directRefs, graphKnown, isCDXProjectRoot(child))
	}
}

// cdxComponentPURL recovers a package URL when a producer stores it in bom-ref only.
func cdxComponentPURL(value cdxComponent) string {
	purl := strings.TrimSpace(value.PURL)
	if purl != "" {
		return purl
	}
	parsed, err := packageurl.FromString(strings.TrimSpace(value.BOMRef))
	if err != nil || parsed.Type == "" || parsed.Name == "" || parsed.Version == "" {
		return ""
	}
	if version := strings.TrimSpace(value.Version); version != "" && version != parsed.Version {
		return ""
	}
	return parsed.ToString()
}

// isCDXProjectRoot recognizes graph applications using standard component types.
func isCDXProjectRoot(component cdxComponent) bool { return component.Type == "application" }

type cdxXML struct {
	Properties []cycloneDXProperty `xml:"properties>property"`
	XMLName    xml.Name            `xml:"bom"`
	XMLNS      string              `xml:"xmlns,attr"`
	Metadata   struct {
		Timestamp string           `xml:"timestamp"`
		Tools     cdxTools         `xml:"tools"`
		Component *cdxXMLComponent `xml:"component"`
	} `xml:"metadata"`
	Components struct {
		Items []cdxXMLComponent `xml:"component"`
	} `xml:"components"`
	Dependencies struct {
		Items []struct {
			Ref       string `xml:"ref,attr"`
			DependsOn []struct {
				Ref string `xml:"ref,attr"`
			} `xml:"dependsOn"`
		} `xml:"dependency"`
	} `xml:"dependencies"`
}

type cdxXMLComponent struct {
	Evidence   *cdxEvidence        `xml:"evidence"`
	Properties []cycloneDXProperty `xml:"properties>property"`
	Type       string              `xml:"type,attr"`
	BOMRef     string              `xml:"bom-ref,attr"`
	Name       string              `xml:"name"`
	Group      string              `xml:"group"`
	Version    string              `xml:"version"`
	PURL       string              `xml:"purl"`
	Scope      string              `xml:"scope"`
	Components []cdxXMLComponent   `xml:"components>component"`
}

func parseCycloneDXXML(data []byte) (Document, error) {
	var input cdxXML
	if err := xml.Unmarshal(data, &input); err != nil {
		return Document{}, err
	}
	if !strings.EqualFold(input.XMLName.Local, "bom") || !strings.Contains(strings.ToLower(input.XMLNS), "cyclonedx") {
		return Document{}, fmt.Errorf("invalid CycloneDX XML root")
	}
	doc := Document{Format: FormatCycloneDXXML, CreatedAt: parseTime(input.Metadata.Timestamp)}
	var metadata *cdxComponent
	if input.Metadata.Component != nil {
		converted := cdxComponentFromXML(*input.Metadata.Component)
		metadata = &converted
	}
	components := make([]cdxComponent, 0, len(input.Components.Items))
	for _, component := range input.Components.Items {
		components = append(components, cdxComponentFromXML(component))
	}
	dependencies := make([]cdxDependency, 0, len(input.Dependencies.Items))
	for _, dependency := range input.Dependencies.Items {
		converted := cdxDependency{Ref: dependency.Ref}
		for _, target := range dependency.DependsOn {
			converted.DependsOn = append(converted.DependsOn, target.Ref)
		}
		dependencies = append(dependencies, converted)
	}
	parseCycloneDXComponents(&doc, metadata, components, dependencies)
	tools, err := json.Marshal(input.Metadata.Tools)
	if err != nil {
		return Document{}, err
	}
	attachDeclaredTools(&doc, tools)
	attachProducerAssertions(&doc, input.Properties)
	return doc, nil
}

// cdxComponentFromXML converts XML component nodes to the shared CycloneDX model.
func cdxComponentFromXML(value cdxXMLComponent) cdxComponent {
	component := cdxComponent{
		Evidence: value.Evidence, Properties: value.Properties, BOMRef: value.BOMRef, Type: value.Type, Name: value.Name,
		Group: value.Group, Version: value.Version, PURL: value.PURL, Scope: value.Scope,
	}
	for _, child := range value.Components {
		component.Components = append(component.Components, cdxComponentFromXML(child))
	}
	return component
}

// retainCDXOccurrences records BOM references before package-level normalization.
func retainCDXOccurrences(document *Document, dependencies []cdxDependency) {
	refs := make(map[string]string)
	nodes := make(map[string]bool)
	appendNodes := func(components []Component, project bool) {
		for i := range components {
			component := &components[i]
			ref := firstNonEmpty(component.BOMRef, component.PURL)
			node := inventory.Occurrence(*component, document.Origin, ref, nil)
			node.Project = project
			for index := range component.Declarations {
				component.Declarations[index].NodeID = node.ID
			}
			if !nodes[node.ID] {
				document.Nodes = append(document.Nodes, node)
				nodes[node.ID] = true
			}
			refs[ref] = node.ID
			if _, exists := refs[component.PURL]; !exists && component.PURL != "" {
				refs[component.PURL] = node.ID
			}
		}
	}
	appendNodes(document.ProjectComponents, true)
	appendNodes(document.Components, false)
	for _, dependency := range dependencies {
		for _, target := range dependency.DependsOn {
			if refs[dependency.Ref] != "" && refs[target] != "" {
				document.Relations = append(document.Relations, inventory.Dependency(refs[dependency.Ref], refs[target]))
			}
		}
	}
}
