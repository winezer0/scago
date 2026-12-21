package sbom

import (
	"errors"
	"github.com/winezer0/scago/inventory"
	"testing"
)

func TestParseRetainsDocumentMetadataForValidEmptySBOM(t *testing.T) {
	data := `{"bomFormat":"CycloneDX","specVersion":"1.6","components":[]}`
	parsed, err := Parse([]byte(data), FormatCycloneDXJSON, "empty.cdx.json", 1024, 10)
	if !errors.Is(err, ErrEmpty) {
		t.Fatalf("Parse() error = %v, want ErrEmpty", err)
	}
	if parsed.Document.Format != inventory.FormatJSON || parsed.Document.Source != SourceImported || parsed.TotalComponents != 0 {
		t.Fatalf("empty parsed SBOM = %#v", parsed)
	}
}
