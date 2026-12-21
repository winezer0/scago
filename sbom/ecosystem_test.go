package sbom

import (
	"bytes"
	"encoding/json"
	"github.com/winezer0/scago/inventory"
	"testing"
)

func TestThirteenEcosystemsPreserveQualifiedIdentity(t *testing.T) {
	for _, purl := range []string{"pkg:npm/%40scope/a@1", "pkg:maven/g/a@1?classifier=tests&type=jar", "pkg:golang/example.test/a@v1.0.0", "pkg:pypi/a@1", "pkg:cargo/a@1", "pkg:gem/a@1", "pkg:nuget/a@1", "pkg:composer/vendor/a@1", "pkg:hex/a@1", "pkg:pub/a@1", "pkg:swift/github.com/a/b@1", "pkg:deb/debian/a@1?arch=amd64&distro=bookworm", "pkg:apk/alpine/a@1?arch=x86_64&distro=3.20"} {
		t.Run(purl, func(t *testing.T) {
			component := Component{PURL: purl, Name: "a", Version: "1", Ecosystem: inventory.EcosystemForPURL(purl)}
			if component.Ecosystem == "" {
				t.Fatal("ecosystem missing")
			}
			document := inventory.Normalize(Document{Components: []Component{component}})
			for _, format := range []string{FormatCycloneDXJSON, FormatSPDXJSON} {
				var data []byte
				var err error
				if format == FormatCycloneDXJSON {
					data, err = MarshalCycloneDX(document)
				} else {
					data, _ = json.Marshal(map[string]any{"spdxVersion": "SPDX-2.3", "packages": []any{map[string]any{"SPDXID": "SPDXRef-a", "name": "a", "versionInfo": "1", "externalRefs": []any{map[string]any{"referenceType": "purl", "referenceLocator": purl}}}}})
				}
				if err != nil {
					t.Fatal(err)
				}
				parsed, err := Parse(data, format, "", 0, 0)
				if err != nil {
					t.Fatal(err)
				}
				if len(parsed.Document.Components) != 1 || parsed.Document.Components[0].ID != document.Components[0].ID {
					t.Fatalf("identity changed in %s", format)
				}
			}
		})
	}
}

func TestOptionalScopeAndGraphOnlyStandardExports(t *testing.T) {
	parsed, err := Parse([]byte(`{"bomFormat":"CycloneDX","specVersion":"1.6","components":[{"type":"library","name":"optional","bom-ref":"optional","purl":"pkg:npm/optional@1","version":"1","scope":"optional"}]}`), FormatCycloneDXJSON, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	component := parsed.Document.Components[0]
	if inventory.DevelopmentOnly(component) || len(component.Declarations) != 1 || component.Declarations[0].Optional == nil || !*component.Declarations[0].Optional {
		t.Fatalf("optional scope lost or treated as development: %+v", component)
	}
	for _, document := range []Document{{}, {Components: []Component{{Name: "anonymous", BOMRef: "source-ref"}}}} {
		data, err := MarshalCycloneDX(document)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(`"components":null`)) || bytes.Contains(data, []byte(`"purl":""`)) {
			t.Fatalf("invalid empty standard fields: %s", data)
		}
	}
}

func TestStandardProvenanceDoesNotMasqueradeAsExecution(t *testing.T) {
	doc := inventory.Normalize(Document{Origin: inventory.Origin{AnalyzerID: "native", AnalyzerVersion: "v1"}, Components: []Component{{PURL: "pkg:npm/a@1", Name: "a", Version: "1", SourceEngines: []string{"native"}, Evidence: []inventory.Reference{{AnalyzerID: "native", Location: &inventory.Location{Path: "package-lock.json"}}}}}})
	data, err := MarshalCycloneDX(doc)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("tanspec:")) || !bytes.Contains(data, []byte("package-lock.json")) {
		t.Fatal(string(data))
	}
	parsed, err := Parse(data, "", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	component := parsed.Document.Components[0]
	if len(component.ToolDeclarations) != 1 || component.ToolDeclarations[0].Name != "native" || len(component.SourceEngines) != 0 || parsed.Document.Origin.AnalyzerID != "" {
		t.Fatal("producer assertions became actual execution provenance")
	}
	if len(component.Evidence) != 1 || component.Evidence[0].Location.Path != "package-lock.json" {
		t.Fatal("file evidence lost")
	}
}
