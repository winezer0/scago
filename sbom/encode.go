package sbom

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"github.com/winezer0/scago/inventory"
	"strings"
)

type cycloneDXDocument struct {
	BomFormat    string                `json:"bomFormat"`
	SpecVersion  string                `json:"specVersion"`
	Version      int                   `json:"version"`
	Metadata     *cycloneDXMetadata    `json:"metadata,omitempty"`
	Components   []cycloneDXComponent  `json:"components"`
	Dependencies []cycloneDXDependency `json:"dependencies,omitempty"`
	Properties   []cycloneDXProperty   `json:"properties,omitempty"`
}

type cycloneDXMetadata struct {
	Component *cycloneDXComponent `json:"component,omitempty"`
	Tools     *cdxTools           `json:"tools,omitempty"`
}

type cycloneDXProperty struct {
	Name  string `json:"name" xml:"name,attr"`
	Value string `json:"value" xml:",chardata"`
}

type cycloneDXComponent struct {
	Properties []cycloneDXProperty `json:"properties,omitempty"`
	Evidence   *cdxEvidence        `json:"evidence,omitempty"`
	Type       string              `json:"type"`
	Name       string              `json:"name"`
	Group      string              `json:"group,omitempty"`
	Version    string              `json:"version,omitempty"`
	PURL       string              `json:"purl,omitempty"`
	BOMRef     string              `json:"bom-ref"`
	Scope      string              `json:"scope,omitempty"`
}

type cycloneDXDependency struct {
	Ref       string   `json:"ref"`
	DependsOn []string `json:"dependsOn,omitempty"`
}

// MarshalCycloneDX writes the normalized component inventory as CycloneDX JSON.
// An omitted schema uses the current contract; an obsolete schema returns
// inventory.ErrSchema instead of converting a historical document.
func MarshalCycloneDX(document Document) ([]byte, error) {
	if document.SchemaVersion != "" && document.SchemaVersion != inventory.SchemaVersion {
		return nil, fmt.Errorf("%w: %q", inventory.ErrSchema, document.SchemaVersion)
	}
	return json.Marshal(cycloneDXProjection(document))
}

func cycloneDXProjection(document Document) cycloneDXDocument {
	document = inventory.StandardProjection(inventory.Normalize(document))
	output := cycloneDXDocument{BomFormat: "CycloneDX", SpecVersion: "1.6", Version: 1, Components: make([]cycloneDXComponent, 0)}
	document = NormalizeProjectRoots(document)
	roots := append([]Component(nil), document.ProjectComponents...)
	rootRefs := ProjectRootReferences(document)
	sort.Slice(roots, func(i, j int) bool {
		return ProjectComponentReference(roots[i]) < ProjectComponentReference(roots[j])
	})
	knownRefs := make(map[string]struct{}, len(roots)+len(document.Components))
	outputRefs := make(map[string]string, len(roots)+len(document.Components))
	for index, root := range roots {
		ref := projectRootOutputRef(root, index)
		knownRefs[ref] = struct{}{}
		if root.PURL != "" {
			outputRefs[root.PURL] = ref
		}
		if root.BOMRef != "" {
			outputRefs[root.BOMRef] = ref
		}
		encoded := encodeComponent(root, "application", ref)
		if index == 0 {
			output.Metadata = &cycloneDXMetadata{Component: &encoded}
			continue
		}
		output.Components = append(output.Components, encoded)
	}
	for index, component := range document.Components {
		if component.PURL != "" {
			if _, isRoot := rootRefs[component.PURL]; isRoot && component.BOMRef == "" {
				continue
			}
		}
		ref := componentOutputRef(component, index)
		if ref == "" && strings.TrimSpace(component.Name) == "" {
			continue
		}
		knownRefs[ref] = struct{}{}
		if component.PURL != "" {
			outputRefs[component.PURL] = ref
		}
		if component.BOMRef != "" {
			outputRefs[component.BOMRef] = ref
		}
		output.Components = append(output.Components, encodeComponent(component, "library", ref))
	}
	dependencies := make(map[string]map[string]struct{})
	for _, edge := range document.Edges {
		from, to := strings.TrimSpace(edge.From), strings.TrimSpace(edge.To)
		if ref, exists := outputRefs[from]; exists {
			from = ref
		}
		if ref, exists := outputRefs[to]; exists {
			to = ref
		}
		if from == "" || to == "" {
			continue
		}
		if _, fromExists := knownRefs[from]; !fromExists {
			continue
		}
		if _, toExists := knownRefs[to]; !toExists {
			continue
		}
		if dependencies[from] == nil {
			dependencies[from] = make(map[string]struct{})
		}
		dependencies[from][to] = struct{}{}
	}
	refs := make([]string, 0, len(dependencies))
	for ref := range dependencies {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	for _, ref := range refs {
		targets := make([]string, 0, len(dependencies[ref]))
		for target := range dependencies[ref] {
			targets = append(targets, target)
		}
		sort.Strings(targets)
		output.Dependencies = append(output.Dependencies, cycloneDXDependency{Ref: ref, DependsOn: targets})
	}
	attachStandardProvenance(&output, document)
	return output
}

// projectRootOutputRef chooses a stable CycloneDX reference for a project root.
func projectRootOutputRef(component Component, index int) string {
	if component.BOMRef != "" {
		return component.BOMRef
	}
	if ref := ProjectComponentReference(component); ref != "" {
		return ref
	}
	if name := strings.TrimSpace(component.Name); name != "" {
		return "urn:scago:project-root:" + name
	}
	return "urn:scago:project-root:" + strconv.Itoa(index)
}

// componentOutputRef chooses a stable CycloneDX reference for a dependency component.
func componentOutputRef(component Component, index int) string {
	if component.BOMRef != "" {
		return component.BOMRef
	}
	if component.PURL != "" {
		return component.PURL
	}
	if component.BOMRef != "" {
		return component.BOMRef
	}
	if component.Name != "" {
		return "urn:scago:component:" + component.Name
	}
	return "urn:scago:component:" + strconv.Itoa(index)
}

// encodeComponent maps normalized component evidence into CycloneDX fields and properties.
func encodeComponent(component Component, kind, ref string) cycloneDXComponent {
	if !inventory.IdentityComplete(component) {
		component.PURL = ""
	}
	var properties []cycloneDXProperty
	if purpose := component.Context[inventory.ContextPurpose]; purpose != "" {
		properties = append(properties, cycloneDXProperty{Name: inventory.CycloneDXPurposeProperty, Value: purpose})
	}
	return cycloneDXComponent{
		Properties: properties,
		Type:       kind, Name: component.Name, Group: component.Namespace, Version: component.Version,
		PURL: component.PURL, BOMRef: ref, Scope: standardScope(component.Scope),
	}
}

// standardScope emits only values defined by CycloneDX.
func standardScope(value string) string {
	switch value {
	case "required", inventory.ScopeOptional, "excluded":
		return value
	default:
		return ""
	}
}
