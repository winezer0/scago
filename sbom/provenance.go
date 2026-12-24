package sbom

import (
	"encoding/json"
	"github.com/winezer0/scago/inventory"
	"sort"
)

type cdxTools struct {
	Components []cdxTool `json:"components,omitempty" xml:"components>component"`
}
type cdxTool struct {
	Type    string `json:"type,omitempty"`
	BOMRef  string `json:"bom-ref,omitempty"`
	Name    string `json:"name" xml:"name"`
	Version string `json:"version,omitempty" xml:"version"`
}
type cdxEvidence struct {
	Occurrences []cdxOccurrence `json:"occurrences,omitempty" xml:"occurrences>occurrence"`
	Identity    []cdxIdentity   `json:"identity,omitempty"`
}
type cdxOccurrence struct {
	Location string `json:"location" xml:"location"`
}
type cdxIdentity struct {
	Field string   `json:"field"`
	Tools []string `json:"tools,omitempty"`
}

// attachStandardProvenance projects file paths and discovery tools using standard fields.
// Coordinates and run evidence stay internal because their conventions are richer.
func attachStandardProvenance(output *cycloneDXDocument, document Document) {
	versions := make(map[string]string)
	for _, component := range append(append([]Component(nil), document.ProjectComponents...), document.Components...) {
		for _, id := range component.SourceEngines {
			versions[id] = ""
		}
		for _, reference := range component.Evidence {
			if reference.AnalyzerID != "" {
				versions[reference.AnalyzerID] = ""
			}
		}
	}
	if document.Origin.AnalyzerID != "" {
		versions[document.Origin.AnalyzerID] = document.Origin.AnalyzerVersion
	}
	names := make([]string, 0, len(versions))
	for name := range versions {
		names = append(names, name)
	}
	sort.Strings(names)
	refs := make(map[string]string)
	tools := &cdxTools{}
	for _, name := range names {
		ref := "urn:scago:tool:" + name
		refs[name] = ref
		tools.Components = append(tools.Components, cdxTool{Type: "application", BOMRef: ref, Name: name, Version: versions[name]})
	}
	if len(names) > 0 {
		if output.Metadata == nil {
			output.Metadata = &cycloneDXMetadata{}
		}
		output.Metadata.Tools = tools
	}
	byRef := make(map[string]Component)
	for i, c := range document.ProjectComponents {
		byRef[projectRootOutputRef(c, i)] = c
	}
	for i, c := range document.Components {
		byRef[componentOutputRef(c, i)] = c
	}
	attach := func(encoded *cycloneDXComponent) {
		component, ok := byRef[encoded.BOMRef]
		if !ok {
			return
		}
		evidence := &cdxEvidence{}
		locations := map[string]bool{}
		sourceTools := map[string]bool{}
		for _, id := range component.SourceEngines {
			if refs[id] != "" {
				sourceTools[refs[id]] = true
			}
		}
		for _, reference := range component.Evidence {
			if reference.Location != nil && reference.Location.Path != "" {
				locations[reference.Location.Path] = true
			}
			if refs[reference.AnalyzerID] != "" {
				sourceTools[refs[reference.AnalyzerID]] = true
			}
		}
		paths := make([]string, 0, len(locations))
		for path := range locations {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			evidence.Occurrences = append(evidence.Occurrences, cdxOccurrence{Location: path})
		}
		toolRefs := make([]string, 0, len(sourceTools))
		for ref := range sourceTools {
			toolRefs = append(toolRefs, ref)
		}
		sort.Strings(toolRefs)
		if len(toolRefs) > 0 {
			field := "name"
			if component.PURL != "" && inventory.IdentityComplete(component) {
				field = "purl"
			}
			evidence.Identity = []cdxIdentity{{Field: field, Tools: toolRefs}}
		}
		if len(evidence.Occurrences) > 0 || len(evidence.Identity) > 0 {
			encoded.Evidence = evidence
		}
	}
	if output.Metadata != nil && output.Metadata.Component != nil {
		attach(output.Metadata.Component)
	}
	for i := range output.Components {
		attach(&output.Components[i])
	}
}

func importOccurrenceEvidence(evidence *cdxEvidence) []inventory.Reference {
	if evidence == nil {
		return nil
	}
	result := make([]inventory.Reference, 0, len(evidence.Occurrences))
	for _, occurrence := range evidence.Occurrences {
		result = append(result, inventory.Reference{Location: &inventory.Location{Path: occurrence.Location, LineBase: -1, ColumnBase: -1}})
	}
	return result
}

func attachDeclaredTools(document *Document, data json.RawMessage) {
	var tools cdxTools
	if len(data) == 0 {
		return
	}
	if json.Unmarshal(data, &tools) != nil {
		if json.Unmarshal(data, &tools.Components) != nil {
			return
		}
	}
	declared := make([]inventory.Tool, 0, len(tools.Components))
	for _, tool := range tools.Components {
		declared = append(declared, inventory.Tool{Name: tool.Name, Version: tool.Version})
	}
	for i := range document.Components {
		document.Components[i].ToolDeclarations = append([]inventory.Tool(nil), declared...)
	}
	for i := range document.ProjectComponents {
		document.ProjectComponents[i].ToolDeclarations = append([]inventory.Tool(nil), declared...)
	}
}
