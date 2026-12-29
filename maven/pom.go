// Package maven reads Maven source evidence without executing project code.
// The initial scanner reports declarations, not a complete transitive resolution.
package maven

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/winezer0/scago/inventory"
)

const (
	DefaultMaxBytes     = 4 << 20
	DefaultMaxDepth     = 64
	maxElements         = 100000
	projectElement      = "project"
	profileElement      = "profile"
	distributionElement = "distributionManagement"
	relocationElement   = "relocation"
	pomNamespace        = "http://maven.apache.org/POM/4.0.0"
)

var (
	ErrInvalidPOM = errors.New("invalid Maven POM")
	ErrLimit      = errors.New("Maven POM exceeds parser limits")
)

// Options owns source identity and bounds. Path is a snapshot-relative evidence
// path. Origin records the actual caller, not a producer assertion in the POM.
type Options struct {
	MaxBytes int
	MaxDepth int
	Path     string
	Origin   inventory.Origin
}

// Field preserves absent versus explicitly empty text. Value retains original
// whitespace and expressions; the parser performs no interpolation.
type Field struct {
	Present bool
	Value   string
}

// UnmarshalXML reads a scalar field and rejects nested markup.
func (field *Field) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	field.Present = true
	var value strings.Builder
	for {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch token := token.(type) {
		case xml.CharData:
			value.Write(token)
		case xml.StartElement:
			return fmt.Errorf("%w: nested scalar %s", ErrInvalidPOM, start.Name.Local)
		case xml.EndElement:
			field.Value = value.String()
			return nil
		}
	}
}

// Element retains uninterpreted XML for future effective-model phases.
type Element struct {
	XMLName    xml.Name
	Attributes []xml.Attr `xml:",any,attr"`
	Content    string     `xml:",innerxml"`
}

// Coordinate is raw source syntax, not a resolved artifact identity.
type Coordinate struct {
	GroupID    Field `xml:"groupId"`
	ArtifactID Field `xml:"artifactId"`
	Version    Field `xml:"version"`
}

// Parent retains a raw parent reference and relativePath presence.
type Parent struct {
	Coordinate
	RelativePath Field `xml:"relativePath"`
}

// DistributionManagement retains the descriptor's own relocation. Deployment
// repositories are not dependency repositories and are never used for lookup.
type DistributionManagement struct {
	Relocation *Coordinate `xml:"relocation"`
}

// Dependency retains direct or managed dependency syntax without selecting it.
type Dependency struct {
	Coordinate
	Type       Field        `xml:"type"`
	Classifier Field        `xml:"classifier"`
	Scope      Field        `xml:"scope"`
	Optional   Field        `xml:"optional"`
	SystemPath Field        `xml:"systemPath"`
	Exclusions []Coordinate `xml:"exclusions>exclusion"`
	Additional []Element    `xml:",any"`
}

// POM is an unexpanded source model. Parent, properties, management and profiles
// are retained but do not alter direct declarations in the initial scanner.
type POM struct {
	XMLName xml.Name
	Coordinate
	ModelVersion Field                   `xml:"modelVersion"`
	Packaging    Field                   `xml:"packaging"`
	Parent       *Parent                 `xml:"parent"`
	Properties   *Element                `xml:"properties"`
	Dependencies []Dependency            `xml:"dependencies>dependency"`
	Managed      []Dependency            `xml:"dependencyManagement>dependencies>dependency"`
	Profiles     []Element               `xml:"profiles>profile"`
	Modules      []Field                 `xml:"modules>module"`
	Repositories []Element               `xml:"repositories>repository"`
	Distribution *DistributionManagement `xml:"distributionManagement"`
	Additional   []Element               `xml:",any"`
}

// Parse reads one UTF-8, ASCII or ISO-8859-1 POM, validates XML and resource limits, and retains
// raw expressions and field presence. It does not access files or the network.
// Other encodings return ErrInvalidPOM. Bounds apply to original source bytes;
// ISO-8859-1 conversion expands them by at most two UTF-8 bytes per input byte.
func Parse(ctx context.Context, data []byte, options Options) (POM, error) {
	if err := ctx.Err(); err != nil {
		return POM{}, err
	}
	if options.MaxBytes <= 0 {
		options.MaxBytes = DefaultMaxBytes
	}
	if options.MaxDepth <= 0 {
		options.MaxDepth = DefaultMaxDepth
	}
	if len(data) > options.MaxBytes {
		return POM{}, ErrLimit
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if err := validateXML(ctx, data, options.MaxDepth); err != nil {
		return POM{}, err
	}
	var pom POM
	if err := decoder(data).Decode(&pom); err != nil {
		return POM{}, fmt.Errorf("%w: %v", ErrInvalidPOM, err)
	}
	if err := ctx.Err(); err != nil {
		return POM{}, err
	}
	return pom, nil
}

func validateXML(ctx context.Context, data []byte, maxDepth int) error {
	return validateXMLDocument(ctx, data, maxDepth, projectElement, pomNamespace)
}

func validateXMLDocument(ctx context.Context, data []byte, maxDepth int, root string, allowedNamespaces ...string) error {
	decoder := decoder(data)
	depth, elements, roots := 0, 0, 0
	var namespace string
	// Singleton fields are rejected rather than silently choosing the last value.
	var seen []map[string]bool
	var names []string
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidPOM, err)
		}
		switch token := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				namespace = token.Name.Space
				validNamespace := namespace == ""
				for _, allowed := range allowedNamespaces {
					validNamespace = validNamespace || namespace == allowed
				}
				if roots != 1 || token.Name.Local != root || !validNamespace {
					return ErrInvalidPOM
				}
			}
			if token.Name.Space != namespace {
				return fmt.Errorf("%w: foreign element namespace", ErrInvalidPOM)
			}
			if depth > 0 && singletonAt(token.Name.Local, names[depth-1]) {
				if seen[depth-1][token.Name.Local] {
					return fmt.Errorf("%w: duplicate %s", ErrInvalidPOM, token.Name.Local)
				}
				seen[depth-1][token.Name.Local] = true
			}
			depth++
			elements++
			if depth > maxDepth || elements > maxElements {
				return ErrLimit
			}
			seen = append(seen, map[string]bool{})
			names = append(names, token.Name.Local)
		case xml.EndElement:
			depth--
			seen = seen[:depth]
			names = names[:depth]
		case xml.Directive:
			return fmt.Errorf("%w: XML directives are unsupported", ErrInvalidPOM)
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(token)) != "" {
				return ErrInvalidPOM
			}
		}
	}
	if roots != 1 {
		return ErrInvalidPOM
	}
	return nil
}

func decoder(data []byte) *xml.Decoder {
	result := xml.NewDecoder(bytes.NewReader(data))
	result.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(label) {
		case "ascii", "us-ascii":
			return asciiReader{input}, nil
		case "iso-8859-1", "iso_8859-1", "latin1":
			data, err := io.ReadAll(input) // input is bounded by the source byte limit.
			if err != nil {
				return nil, err
			}
			var converted strings.Builder
			converted.Grow(len(data))
			for _, value := range data {
				converted.WriteRune(rune(value))
			}
			return strings.NewReader(converted.String()), nil
		default:
			return nil, fmt.Errorf("unsupported POM charset")
		}
	}
	return result
}

type asciiReader struct{ io.Reader }

func (reader asciiReader) Read(data []byte) (int, error) {
	count, err := reader.Reader.Read(data)
	for _, value := range data[:count] {
		if value > 127 {
			return 0, fmt.Errorf("non-ASCII byte in ASCII POM")
		}
	}
	return count, err
}

func singleton(name string) bool {
	switch name {
	case "groupId", "artifactId", "version", "modelVersion", "parent", "relativePath", "type", "classifier", "scope", "optional", "systemPath", "properties", "dependencyManagement", "dependencies", "profiles", "modules", "packaging":
		return true
	}
	return false
}

func singletonAt(name, parent string) bool {
	return singleton(name) || name == relocationElement && parent == distributionElement ||
		name == distributionElement && (parent == projectElement || parent == profileElement)
}
