package sbom

import (
	"github.com/winezer0/scago/inventory"
	"strings"
	"testing"
)

func TestUnresolvedIdentityNotExportedAsPURL(t *testing.T) {
	d := inventory.Normalize(inventory.Document{Components: []inventory.Component{{PURL: "pkg:maven/org.openjfx/javafx-base@21?classifier=%24%7Bjavafx.platform%7D", Name: "javafx-base", Namespace: "org.openjfx", Version: "21", Ecosystem: "Maven"}}})
	data, err := MarshalCycloneDX(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"purl"`) {
		t.Fatalf("unresolved purl exported: %s", data)
	}
	if !strings.Contains(string(data), "javafx-base") {
		t.Fatal("component lost")
	}
}
