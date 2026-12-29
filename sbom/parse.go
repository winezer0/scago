package sbom

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/winezer0/scago/inventory"
	"path/filepath"
	"strings"
	"time"

	packageurl "github.com/package-url/packageurl-go"
)

const (
	FormatAuto           = "auto"
	FormatCycloneDXJSON  = "cyclonedx-json"
	FormatCycloneDXXML   = "cyclonedx-xml"
	FormatSPDXJSON       = "spdx-json"
	FormatSPDXTagValue   = "spdx-tagvalue"
	DefaultMaxBytes      = 64 << 20
	DefaultMaxComponents = 50000
)

const (
	// UnscannableReasonMissingPURL identifies a component without a package URL.
	UnscannableReasonMissingPURL = "missing_purl"
	// UnscannableReasonInvalidPURL identifies a component with an invalid package URL.
	UnscannableReasonInvalidPURL = "invalid_purl"
	// UnscannableReasonNoVersion identifies a component without a package version.
	UnscannableReasonNoVersion = "no_version"
	// UnscannableReasonUnsupportedEcosystem identifies a package URL type without a supported ecosystem mapping.
	UnscannableReasonUnsupportedEcosystem = "unsupported_ecosystem"
)

var (
	ErrTooLarge             = errors.New("SBOM exceeds the configured size limit")
	ErrUnparsable           = errors.New("SBOM content does not match a supported format")
	ErrEmpty                = errors.New("SBOM must contain at least one component")
	ErrTooManyComponents    = errors.New("SBOM exceeds the configured component limit")
	ErrNoScannableComponent = errors.New("SBOM contains no component that can be matched")
)

type Unscannable struct {
	PURL          string   `json:"purl,omitempty"`
	Name          string   `json:"name,omitempty"`
	Reason        string   `json:"reason"`
	SourceEngines []string `json:"source_engines,omitempty"`
}

type Parsed struct {
	Document        Document      `json:"document"`
	Unscannable     []Unscannable `json:"unscannable,omitempty"`
	Scannable       int           `json:"scannable_count"`
	TotalComponents int           `json:"component_count"`
}

// Parse validates and normalizes supported CycloneDX and SPDX SBOM documents.
func Parse(data []byte, requestedFormat, filename string, maxBytes int64, maxComponents int) (Parsed, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	if int64(len(data)) > maxBytes {
		return Parsed{}, ErrTooLarge
	}
	if maxComponents <= 0 {
		maxComponents = DefaultMaxComponents
	}
	format := detectFormat(data)
	requestedFormat = strings.ToLower(strings.TrimSpace(requestedFormat))
	if requestedFormat == "" {
		requestedFormat = FormatAuto
	}
	if requestedFormat != FormatAuto && requestedFormat != format {
		return Parsed{}, fmt.Errorf("%w: requested %s, content is %s", ErrUnparsable, requestedFormat, format)
	}
	if format == "" || !filenameMatches(filename, format) {
		return Parsed{}, ErrUnparsable
	}
	var doc Document
	var err error
	switch format {
	case FormatCycloneDXJSON:
		doc, err = parseCycloneDXJSON(data)
	case FormatCycloneDXXML:
		doc, err = parseCycloneDXXML(data)
	case FormatSPDXJSON:
		doc, err = parseSPDXJSON(data)
	case FormatSPDXTagValue:
		doc, err = parseSPDXTagValue(data)
	default:
		err = ErrUnparsable
	}
	if err != nil {
		return Parsed{}, fmt.Errorf("%w: %v", ErrUnparsable, err)
	}
	doc.Format = format
	doc.Source = SourceImported
	doc = inventory.NormalizeProjectRoots(doc)
	total := len(doc.Components) + len(doc.ProjectComponents)
	if total > maxComponents {
		return Parsed{}, ErrTooManyComponents
	}
	doc = inventory.Normalize(doc)
	if len(doc.Components)+len(doc.ProjectComponents) == 0 {
		return Parsed{Document: doc}, ErrEmpty
	}
	if len(doc.Components)+len(doc.ProjectComponents) > maxComponents {
		return Parsed{}, ErrTooManyComponents
	}
	parsed, err := Validate(doc)
	parsed.TotalComponents = total
	return parsed, err
}

func detectFormat(data []byte) string {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return ""
	}
	if trimmed[0] == '{' {
		var header map[string]json.RawMessage
		if json.Unmarshal(trimmed, &header) != nil {
			return ""
		}
		var bomFormat, spdxVersion string
		_ = json.Unmarshal(header["bomFormat"], &bomFormat)
		_ = json.Unmarshal(header["spdxVersion"], &spdxVersion)
		switch {
		case strings.EqualFold(bomFormat, "CycloneDX"):
			return FormatCycloneDXJSON
		case strings.HasPrefix(strings.ToUpper(spdxVersion), "SPDX-2."):
			return FormatSPDXJSON
		default:
			return ""
		}
	}
	if trimmed[0] == '<' {
		var root struct {
			XMLName xml.Name
			XMLNS   string `xml:"xmlns,attr"`
		}
		if xml.Unmarshal(trimmed, &root) == nil && strings.EqualFold(root.XMLName.Local, "bom") && strings.Contains(strings.ToLower(root.XMLNS), "cyclonedx") {
			return FormatCycloneDXXML
		}
		return ""
	}
	if bytes.HasPrefix(bytes.ToUpper(trimmed), []byte("SPDXVERSION:")) {
		return FormatSPDXTagValue
	}
	return ""
}

func filenameMatches(filename, format string) bool {
	if strings.TrimSpace(filename) == "" {
		return true
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch format {
	case FormatCycloneDXJSON, FormatSPDXJSON:
		return ext == ".json" || ext == ".spdx.json" || ext == ".cdx.json"
	case FormatCycloneDXXML:
		return ext == ".xml"
	case FormatSPDXTagValue:
		return ext == ".spdx" || ext == ".spdx-tv" || ext == ".txt"
	default:
		return false
	}
}

// Validate checks an internal inventory directly, preserving declarations and provenance.
func Validate(doc Document) (Parsed, error) {
	doc = inventory.NormalizeProjectRoots(doc)
	total := len(doc.Components) + len(doc.ProjectComponents)
	if total > DefaultMaxComponents {
		return Parsed{}, ErrTooManyComponents
	}
	doc = inventory.Normalize(doc)
	parsed, err := validateComponents(doc)
	parsed.TotalComponents = total
	return parsed, err
}

func validateComponents(doc Document) (Parsed, error) {
	doc = NormalizeProjectRoots(doc)
	referenceAliases := make(map[string]string)
	for index := range doc.ProjectComponents {
		root := &doc.ProjectComponents[index]
		root.PURL = strings.TrimSpace(root.PURL)
		root.BOMRef = strings.TrimSpace(root.BOMRef)
		originalPURL := root.PURL
		if root.PURL == "" {
			continue
		}
		if parsed, err := packageurl.FromString(root.PURL); err == nil {
			root.PURL = parsed.ToString()
			root.Name = firstNonEmpty(root.Name, parsed.Name)
			root.Namespace = firstNonEmpty(root.Namespace, parsed.Namespace)
			root.Version = firstNonEmpty(root.Version, parsed.Version)
			root.Ecosystem = ecosystemForPURLType(parsed.Type)
			referenceAliases[originalPURL] = root.PURL
			if root.BOMRef != "" {
				referenceAliases[root.BOMRef] = root.PURL
			}
		}
	}
	doc.ProjectPURL = ""
	doc = NormalizeProjectRoots(doc)
	result := Parsed{Document: doc, TotalComponents: len(doc.Components) + len(doc.ProjectComponents)}
	seen := make(map[string]int, len(doc.Components))
	components := make([]Component, 0, len(doc.Components))
	for _, component := range doc.Components {
		component.PURL = strings.TrimSpace(component.PURL)
		component.Name = strings.TrimSpace(component.Name)
		component.Version = strings.TrimSpace(component.Version)
		if component.PURL == "" {
			result.Unscannable = append(result.Unscannable, Unscannable{Name: component.Name, Reason: UnscannableReasonMissingPURL, SourceEngines: component.SourceEngines})
			components = append(components, component)
			continue
		}
		originalPURL := component.PURL
		parsed, err := packageurl.FromString(component.PURL)
		if err != nil {
			result.Unscannable = append(result.Unscannable, Unscannable{PURL: component.PURL, Name: component.Name, Reason: UnscannableReasonInvalidPURL, SourceEngines: component.SourceEngines})
			components = append(components, component)
			continue
		}
		component.PURL = parsed.ToString()
		referenceAliases[originalPURL] = component.PURL
		if component.BOMRef != "" {
			referenceAliases[component.BOMRef] = component.PURL
		}
		component.Name = firstNonEmpty(component.Name, parsed.Name)
		component.Namespace = firstNonEmpty(component.Namespace, parsed.Namespace)
		component.Version = firstNonEmpty(component.Version, parsed.Version)
		component.Ecosystem = ecosystemForPURLType(parsed.Type)
		if component.Version == "" {
			result.Unscannable = append(result.Unscannable, Unscannable{PURL: component.PURL, Name: component.Name, Reason: UnscannableReasonNoVersion, SourceEngines: component.SourceEngines})
		} else if component.Ecosystem == "" {
			result.Unscannable = append(result.Unscannable, Unscannable{PURL: component.PURL, Name: component.Name, Reason: UnscannableReasonUnsupportedEcosystem, SourceEngines: component.SourceEngines})
		}
		if index, ok := seen[inventory.ComponentID(component, doc.Origin)]; ok {
			inventory.MergeComponentEvidence(&components[index], component)
			continue
		}
		seen[inventory.ComponentID(component, doc.Origin)] = len(components)
		if component.Version != "" && component.Ecosystem != "" {
			result.Scannable++
		}
		components = append(components, component)
	}
	for index := range doc.Edges {
		if reference, exists := referenceAliases[doc.Edges[index].From]; exists {
			doc.Edges[index].From = reference
		} else {
			doc.Edges[index].From = canonicalProjectPURL(doc.Edges[index].From)
		}
		if reference, exists := referenceAliases[doc.Edges[index].To]; exists {
			doc.Edges[index].To = reference
		} else {
			doc.Edges[index].To = canonicalProjectPURL(doc.Edges[index].To)
		}
	}
	doc.Edges = NormalizeEdges(doc.Edges)
	result.Document = doc
	result.Document.Components = components
	if result.Scannable == 0 {
		return result, ErrNoScannableComponent
	}
	result.Document.Components = components
	return result, nil
}

func ecosystemForPURLType(value string) string { return inventory.EcosystemForType(value) }

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// parseTime parses an RFC3339 SBOM timestamp and returns the zero value for invalid input.
func parseTime(value string) (result time.Time) {
	result, _ = time.Parse(time.RFC3339, strings.TrimSpace(value))
	return result
}

// HasAuditDeclarations permits a versionless inventory with declarations while
// preserving rejection of malformed identities and unsupported ecosystems.
func HasAuditDeclarations(parsed Parsed) bool {
	if len(parsed.Document.Components) == 0 {
		return false
	}
	for _, component := range parsed.Unscannable {
		if component.Reason != UnscannableReasonNoVersion {
			return false
		}
	}
	found := false
	for _, component := range parsed.Document.Components {
		if component.Ecosystem == "" {
			return false
		}
		if component.Version == "" && component.DeclaredVersion != "" {
			found = true
		}
	}
	return found
}
