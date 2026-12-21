package sbom

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/winezer0/scago/inventory"
	"sort"
	"strings"
)

const (
	spdxDocumentRef  = "SPDXRef-DOCUMENT"
	spdxDocumentName = "SPDX document"
)

type spdxJSON struct {
	CreationInfo struct {
		Created  string   `json:"created"`
		Creators []string `json:"creators"`
	} `json:"creationInfo"`
	Packages []struct {
		SPDXID       string `json:"SPDXID"`
		Name         string `json:"name"`
		Version      string `json:"versionInfo"`
		Comment      string `json:"comment"`
		ExternalRefs []struct {
			Category string `json:"referenceCategory"`
			Type     string `json:"referenceType"`
			Locator  string `json:"referenceLocator"`
		} `json:"externalRefs"`
	} `json:"packages"`
	Relationships []struct {
		From string `json:"spdxElementId"`
		Type string `json:"relationshipType"`
		To   string `json:"relatedSpdxElement"`
	} `json:"relationships"`
}

type spdxRelationship struct {
	from string
	kind string
	to   string
}

func parseSPDXJSON(data []byte) (Document, error) {
	var input spdxJSON
	if err := json.Unmarshal(data, &input); err != nil {
		return Document{}, err
	}
	doc := Document{Format: FormatSPDXJSON, CreatedAt: parseTime(input.CreationInfo.Created)}
	packageIndexes := make(map[string]int, len(input.Packages))
	for _, pkg := range input.Packages {
		component := Component{BOMRef: pkg.SPDXID, Name: pkg.Name, Version: pkg.Version}
		for _, ref := range pkg.ExternalRefs {
			if strings.EqualFold(ref.Type, "purl") || strings.Contains(strings.ToLower(ref.Locator), "pkg:") {
				component.PURL = strings.TrimSpace(ref.Locator)
				break
			}
		}
		if pkg.SPDXID != "" {
			packageIndexes[pkg.SPDXID] = len(doc.Components)
		}
		doc.Components = append(doc.Components, component)
	}
	relationships := make([]spdxRelationship, 0, len(input.Relationships))
	for _, relationship := range input.Relationships {
		relationships = append(relationships, spdxRelationship{from: relationship.From, kind: relationship.Type, to: relationship.To})
	}
	applySPDXRelationships(&doc, packageIndexes, relationships)
	retainSPDXOccurrences(&doc, relationships)
	attachSPDXTools(&doc, input.CreationInfo.Creators)
	return doc, nil
}

func parseSPDXTagValue(data []byte) (Document, error) {
	var doc Document
	var current *Component
	var creators []string
	var relationships []spdxRelationship
	packageIDs := make(map[string]int)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 64*1024), DefaultMaxBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return Document{}, fmt.Errorf("invalid SPDX tag-value line")
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "SPDXVersion":
			if !strings.HasPrefix(strings.ToUpper(value), "SPDX-2.") {
				return Document{}, fmt.Errorf("unsupported SPDX version")
			}
		case "Creator":
			creators = append(creators, value)
		case "Created":
			doc.CreatedAt = parseTime(value)
		case "PackageName":
			if current != nil {
				doc.Components = append(doc.Components, *current)
			}
			current = &Component{Name: value}
		case "SPDXID":
			if current != nil {
				packageIDs[value] = len(doc.Components)
				current.BOMRef = value
			}
		case "PackageVersion":
			if current != nil {
				current.Version = value
			}
		case "ExternalRef":
			if current != nil {
				parts := strings.Fields(value)
				if len(parts) >= 3 && strings.EqualFold(parts[0], "PACKAGE-MANAGER") && strings.EqualFold(parts[1], "purl") {
					current.PURL = strings.Join(parts[2:], " ")
				}
			}
		case "Relationship":
			parts := strings.Fields(value)
			if len(parts) >= 3 {
				relationships = append(relationships, spdxRelationship{from: parts[0], kind: parts[1], to: parts[2]})
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Document{}, err
	}
	if current != nil {
		doc.Components = append(doc.Components, *current)
	}
	if len(doc.Components) == 0 {
		return Document{}, fmt.Errorf("SPDX document has no packages")
	}
	applySPDXRelationships(&doc, packageIDs, relationships)
	retainSPDXOccurrences(&doc, relationships)
	attachSPDXTools(&doc, creators)
	return doc, nil
}

// applySPDXRelationships follows SPDX package roots and normalizes package identifiers to PURLs.
func applySPDXRelationships(document *Document, packageIndexes map[string]int, relationships []spdxRelationship) {
	describedRoots := make(map[string]bool)
	for _, relationship := range relationships {
		if strings.EqualFold(relationship.kind, "DESCRIBES") && strings.EqualFold(relationship.from, spdxDocumentRef) {
			describedRoots[relationship.to] = true
		}
	}
	describedRootIDs := make([]string, 0, len(describedRoots))
	rootIndexes := make(map[int]struct{}, len(describedRoots))
	for root := range describedRoots {
		describedRootIDs = append(describedRootIDs, root)
	}
	sort.Strings(describedRootIDs)
	rootIDs := make([]string, 0, len(describedRootIDs))
	for _, root := range describedRootIDs {
		index, ok := packageIndexes[root]
		if !ok || index < 0 || index >= len(document.Components) {
			continue
		}
		rootIDs = append(rootIDs, root)
		component := document.Components[index]
		component.BOMRef = root
		document.ProjectComponents = append(document.ProjectComponents, component)
		rootIndexes[index] = struct{}{}
	}
	if len(rootIDs) == 0 && spdxDocumentHasDirectDependencies(relationships) {
		document.ProjectComponents = append(document.ProjectComponents, Component{Name: spdxDocumentName, BOMRef: spdxDocumentRef})
	}

	rootTargets := make(map[string]bool)
	for _, relationship := range relationships {
		if describedRoots[relationship.from] && strings.EqualFold(relationship.kind, "DEPENDS_ON") {
			rootTargets[relationship.to] = true
		}
	}
	if len(rootIDs) > 1 {
		for _, relationship := range relationships {
			if strings.EqualFold(relationship.from, spdxDocumentRef) && strings.EqualFold(relationship.kind, "DEPENDS_ON") && !rootTargets[relationship.to] {
				document.ProjectComponents = append(document.ProjectComponents, Component{Name: spdxDocumentName, BOMRef: spdxDocumentRef})
				break
			}
		}
	}
	for _, relationship := range relationships {
		if !strings.EqualFold(relationship.kind, "DEPENDS_ON") {
			continue
		}
		from, to := relationship.from, relationship.to
		isDocument := strings.EqualFold(from, spdxDocumentRef)
		if isDocument || describedRoots[from] {
			markSPDXDirect(document, packageIndexes, to)
		}
		if componentIndex, ok := packageIndexes[from]; ok && componentIndex >= 0 && componentIndex < len(document.Components) && document.Components[componentIndex].PURL != "" {
			from = document.Components[componentIndex].PURL
		}
		if componentIndex, ok := packageIndexes[to]; ok && componentIndex >= 0 && componentIndex < len(document.Components) && document.Components[componentIndex].PURL != "" {
			to = document.Components[componentIndex].PURL
		}
		if isDocument && len(rootIDs) == 1 {
			root := spdxPackageReference(document, packageIndexes, rootIDs[0])
			document.Edges = append(document.Edges, Edge{From: root, To: to, Relationship: RelationshipDependsOn})
			continue
		}
		// A document-level edge has no module ownership. Never turn it into
		// an edge from every described module; explicit module edges win.
		if isDocument && len(rootIDs) > 1 && rootTargets[relationship.to] {
			continue
		}
		document.Edges = append(document.Edges, Edge{From: from, To: to, Relationship: RelationshipDependsOn})
	}
	if len(rootIndexes) > 0 {
		components := make([]Component, 0, len(document.Components)-len(rootIndexes))
		for index, component := range document.Components {
			if _, isRoot := rootIndexes[index]; !isRoot {
				components = append(components, component)
			}
		}
		document.Components = components
	}
}

// spdxDocumentHasDirectDependencies reports document-level dependency edges that need a graph root.
func spdxDocumentHasDirectDependencies(relationships []spdxRelationship) bool {
	for _, relationship := range relationships {
		if strings.EqualFold(relationship.from, spdxDocumentRef) && strings.EqualFold(relationship.kind, "DEPENDS_ON") {
			return true
		}
	}
	return false
}

// spdxPackageReference resolves an SPDX package ID to its PURL when available.
func spdxPackageReference(document *Document, packageIndexes map[string]int, packageID string) string {
	if index, ok := packageIndexes[packageID]; ok && index >= 0 && index < len(document.Components) {
		if purl := strings.TrimSpace(document.Components[index].PURL); purl != "" {
			return purl
		}
	}
	return packageID
}

func markSPDXDirect(document *Document, packageIndexes map[string]int, packageID string) {
	if index, ok := packageIndexes[packageID]; ok && index >= 0 && index < len(document.Components) {
		document.Components[index].Direct = true
	}
}

// retainSPDXOccurrences keeps package IDs before PURL normalization can join them.
func retainSPDXOccurrences(document *Document, relationships []spdxRelationship) {
	var dependencies []cdxDependency
	for _, relation := range relationships {
		if !strings.EqualFold(relation.kind, "DEPENDS_ON") {
			continue
		}
		from := relation.from
		if from == spdxDocumentRef && len(document.ProjectComponents) == 1 {
			from = document.ProjectComponents[0].BOMRef
		}
		dependencies = append(dependencies, cdxDependency{Ref: from, DependsOn: []string{relation.to}})
	}
	retainCDXOccurrences(document, dependencies)
}
func attachSPDXTools(document *Document, creators []string) {
	var tools []inventory.Tool
	for _, creator := range creators {
		if name, ok := strings.CutPrefix(creator, "Tool:"); ok {
			tools = append(tools, inventory.Tool{Name: strings.TrimSpace(name)})
		}
	}
	for i := range document.Components {
		document.Components[i].ToolDeclarations = append([]inventory.Tool(nil), tools...)
	}
	for i := range document.ProjectComponents {
		document.ProjectComponents[i].ToolDeclarations = append([]inventory.Tool(nil), tools...)
	}
}
