package inventory

import (
	"strings"
	"time"

	packageurl "github.com/package-url/packageurl-go"
)

const (
	SourceGenerated = "generated"
	SourceImported  = "imported"
)

// Document is the normalized component inventory exchanged by analyzers and matchers.
type Document struct {
	Graphs            []Graph            `json:"graphs,omitempty"`
	Resolution        *ResolutionContext `json:"resolution,omitempty"`
	Analysis          *Analysis          `json:"analysis,omitempty"`
	SchemaVersion     string             `json:"schema_version"`
	Origin            Origin             `json:"origin"`
	Nodes             []Node             `json:"nodes,omitempty"`
	Relations         []Relation         `json:"relations,omitempty"`
	Declarations      []Declaration      `json:"declarations,omitempty"`
	Decisions         []Decision         `json:"decisions,omitempty"`
	Diagnostics       []Diagnostic       `json:"diagnostics,omitempty"`
	ProjectPURL       string             `json:"project_purl,omitempty"` // Legacy alias; empty when more than one root is present.
	ProjectComponents []Component        `json:"project_components,omitempty"`
	Format            string             `json:"format"`
	Source            string             `json:"source"`
	Components        []Component        `json:"components"`
	Edges             []Edge             `json:"edges,omitempty"`
	CreatedAt         time.Time          `json:"created_at,omitempty"`
}

// Component identifies one software package using its canonical package URL.
type Component struct {
	IdentityStatus   string            `json:"identity_status,omitempty"`
	ID               string            `json:"id"`
	Context          map[string]string `json:"context,omitempty"`
	Evidence         []Reference       `json:"evidence,omitempty"`
	Declarations     []Declaration     `json:"declarations,omitempty"`
	ToolDeclarations []Tool            `json:"tool_declarations,omitempty"`
	BOMRef           string            `json:"bom_ref,omitempty"`
	DeclaredVersion  string            `json:"declared_version,omitempty"`
	VersionSource    string            `json:"version_source,omitempty"`
	PURL             string            `json:"purl"`
	Name             string            `json:"name"`
	Namespace        string            `json:"namespace,omitempty"`
	Version          string            `json:"version,omitempty"`
	Ecosystem        string            `json:"ecosystem"`
	Direct           bool              `json:"direct"`
	Scope            string            `json:"scope,omitempty"`
	SourceEngines    []string          `json:"source_engines,omitempty"`
}

// NormalizeProjectRoots combines plural project roots with the legacy single-root field.
func NormalizeProjectRoots(document Document) Document {
	roots := append([]Component(nil), document.ProjectComponents...)
	legacyPURL := canonicalProjectPURL(document.ProjectPURL)
	if legacyPURL != "" {
		found := false
		for _, root := range roots {
			if canonicalProjectPURL(root.PURL) == legacyPURL {
				found = true
				break
			}
		}
		if !found {
			for _, component := range document.Components {
				if canonicalProjectPURL(component.PURL) == legacyPURL {
					roots = append(roots, component)
					found = true
					break
				}
			}
		}
		if !found {
			roots = append(roots, Component{PURL: legacyPURL})
		}
	}

	unique := make([]Component, 0, len(roots))
	seen := make(map[string]int, len(roots))
	for _, root := range roots {
		root.BOMRef = strings.TrimSpace(root.BOMRef)
		root.PURL = canonicalProjectPURL(root.PURL)
		root.Name = strings.TrimSpace(root.Name)
		key := root.BOMRef
		if key == "" {
			key = root.PURL
		}
		if key == "" {
			key = strings.Join([]string{root.Namespace, root.Name, root.Version}, "\x00")
		}
		componentID := root.ID
		if componentID == "" {
			componentID = ComponentID(root, document.Origin)
		}
		key = componentID + "\x00" + key
		if index, exists := seen[key]; exists {
			MergeComponentEvidence(&unique[index], root)
			continue
		}
		seen[key] = len(unique)
		unique = append(unique, root)
	}
	document.ProjectComponents = unique
	document.ProjectPURL = ""
	if len(unique) == 1 {
		document.ProjectPURL = unique[0].PURL
	}
	return document
}

// canonicalProjectPURL normalizes a valid package URL and retains invalid references for graph preservation.
func canonicalProjectPURL(value string) string {
	value = strings.TrimSpace(value)
	if parsed, err := packageurl.FromString(value); err == nil {
		return parsed.ToString()
	}
	return value
}

// ProjectRootReferences returns PURLs and original BOM references for each project root.
func ProjectRootReferences(document Document) map[string]struct{} {
	document = NormalizeProjectRoots(document)
	refs := make(map[string]struct{}, len(document.ProjectComponents)*2+1)
	for _, root := range document.ProjectComponents {
		if root.PURL != "" {
			refs[root.PURL] = struct{}{}
		}
		if root.BOMRef != "" {
			refs[root.BOMRef] = struct{}{}
		}
	}
	if document.ProjectPURL != "" {
		refs[document.ProjectPURL] = struct{}{}
	}
	return refs
}

// ProjectComponentReference returns the stable graph reference used for a project root.
func ProjectComponentReference(component Component) string {
	if component.PURL != "" {
		return component.PURL
	}
	return component.BOMRef
}

// EcosystemForPURL returns the OSV ecosystem mapped from a package URL type.
func EcosystemForPURL(value string) string {
	parsed, err := packageurl.FromString(strings.TrimSpace(value))
	if err != nil {
		return ""
	}
	return EcosystemForType(parsed.Type)
}

// Edge records a dependency relationship between two component PURLs.
type Edge struct {
	From         string `json:"from"`
	To           string `json:"to"`
	Relationship string `json:"relationship,omitempty"`
}

// ForMatching keeps matchable versioned components without applying an audit
// scope. Call Result.ForScope first when the task explicitly excludes development
// dependencies or transitive occurrences. The original inventory is preserved.
func ForMatching(document Document) Document {
	document = NormalizeProjectRoots(ownDocument(document))
	projectIDs := make(map[string]bool, len(document.ProjectComponents))
	for _, root := range document.ProjectComponents {
		projectIDs[ComponentID(root, document.Origin)] = true
	}
	rootRefChanges := make(map[string]string, len(document.ProjectComponents))
	for index := range document.ProjectComponents {
		root := &document.ProjectComponents[index]
		oldRef := ProjectComponentReference(*root)
		oldBOMRef := root.BOMRef
		if root.PURL != "" {
			if parsed, err := packageurl.FromString(root.PURL); err == nil && parsed.Version != "" {
				parsed.Version = ""
				root.PURL = parsed.ToString()
			}
		}
		root.Version, root.DeclaredVersion, root.VersionSource = "", "", ""
		newRef := ProjectComponentReference(*root)
		if oldRef != "" && newRef != "" {
			rootRefChanges[oldRef] = newRef
		}
		if oldBOMRef != "" && newRef != "" {
			rootRefChanges[oldBOMRef] = newRef
		}
	}
	document.ProjectPURL = ""
	document = NormalizeProjectRoots(document)
	rootRefs := ProjectRootReferences(document)
	if len(document.ProjectComponents) == 1 {
		document.ProjectPURL = document.ProjectComponents[0].PURL
	}

	components := make([]Component, 0, len(document.Components))
	identities := make(map[string]bool)
	for _, component := range document.Components {
		if !IdentityComplete(component) || component.PURL == "" || component.Ecosystem == "" {
			continue
		}
		if projectIDs[ComponentID(component, document.Origin)] {
			continue
		}
		if component.Version == "" {
			continue
		}
		components = append(components, component)
		identities[component.PURL] = true
	}
	edges := make([]Edge, 0, len(document.Edges))
	for _, edge := range document.Edges {
		if nextRef, changed := rootRefChanges[edge.From]; changed {
			edge.From = nextRef
		}
		if nextRef, changed := rootRefChanges[edge.To]; changed {
			edge.To = nextRef
		}
		_, fromIsRoot := rootRefs[edge.From]
		_, toIsRoot := rootRefs[edge.To]
		if (identities[edge.From] || fromIsRoot) && (identities[edge.To] || toIsRoot) {
			edges = append(edges, edge)
		}
	}
	document.Components, document.Edges = components, edges
	if len(document.Nodes) > 0 {
		return RetainGraph(document)
	}
	return document
}

// DevelopmentOnly reports an explicit development classification on every declaration.
// Unknown scopes remain eligible for matching rather than silently losing coverage.
func DevelopmentOnly(component Component) bool {
	if len(component.Declarations) == 0 {
		return component.Scope == ScopeDevelopment
	}
	for _, declaration := range component.Declarations {
		if declaration.Scope != ScopeDevelopment {
			return false
		}
	}
	return true
}
