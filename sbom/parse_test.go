package sbom

import (
	"errors"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestParseCycloneDXNormalizesAndDeduplicatesPackages(t *testing.T) {
	data := []byte(`{"bomFormat":"CycloneDX","specVersion":"1.5","version":1,"components":[{"type":"library","name":" lodash ","version":"4.17.20","purl":" pkg:npm/lodash@4.17.20 "},{"type":"library","name":"lodash","version":"4.17.20","purl":"pkg:npm/lodash@4.17.20"}]}`)
	parsed, err := Parse(data, FormatAuto, "inventory.json", 1024, 10)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.TotalComponents != 2 || parsed.Scannable != 1 || len(parsed.Document.Components) != 1 {
		t.Fatalf("parsed inventory = %#v", parsed)
	}
	component := parsed.Document.Components[0]
	if component.PURL != "pkg:npm/lodash@4.17.20" || component.Name != "lodash" || component.Ecosystem != "npm" || parsed.Document.Source != SourceImported {
		t.Fatalf("normalized component = %#v", component)
	}
}

func TestDuplicateSBOMRecordsKeepRawLimitsAndValidOccurrenceReadback(t *testing.T) {
	data := []byte(`{"bomFormat":"CycloneDX","specVersion":"1.5","version":1,"components":[{"type":"library","name":"a","version":"1","purl":"pkg:npm/a@1"},{"type":"library","name":"a","version":"1","purl":"pkg:npm/a@1"}]}`)
	if _, err := Parse(data, FormatAuto, "", 0, 1); !errors.Is(err, ErrTooManyComponents) {
		t.Fatalf("dedup bypassed raw input limit: %v", err)
	}
	parsed, err := Parse(data, FormatAuto, "", 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := inventory.Marshal(parsed.Document)
	if err != nil {
		t.Fatal(err)
	}
	read, err := inventory.Unmarshal(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.TotalComponents != 2 || len(read.Components) != 1 || len(read.Nodes) != 1 {
		t.Fatal("duplicate raw records became duplicate graph IDs")
	}
}

func TestParseCycloneDXRecoversPURLFromPackageBOMRef(t *testing.T) {
	data := []byte(`{"bomFormat":"CycloneDX","specVersion":"1.6","version":1,"components":[{"type":"library","name":"mango-plugin-ad","version":"1.0.1-beta.1","bom-ref":"pkg:npm/%40vplayer/mango-plugin-ad@1.0.1-beta.1"},{"type":"library","name":"opaque","version":"1.0.0","bom-ref":"urn:opensca:component:opaque"},{"type":"library","name":"mismatched","version":"2.0.0","bom-ref":"pkg:npm/mismatched@1.0.0"}],"dependencies":[{"ref":"pkg:npm/%40vplayer/mango-plugin-ad@1.0.1-beta.1","dependsOn":["urn:opensca:component:opaque"]}]}`)
	parsed, err := Parse(data, FormatCycloneDXJSON, "inventory.cdx.json", 2048, 10)
	if err != nil {
		t.Fatal(err)
	}

	component := parsed.Document.Components[0]
	if component.PURL != "pkg:npm/%40vplayer/mango-plugin-ad@1.0.1-beta.1" || component.Namespace != "@vplayer" || component.Ecosystem != "npm" {
		t.Fatalf("component recovered from bom-ref = %#v", component)
	}
	unscannable := make(map[string]string, len(parsed.Unscannable))
	for _, component := range parsed.Unscannable {
		unscannable[component.Name] = component.Reason
	}
	if parsed.Scannable != 1 || len(unscannable) != 2 || unscannable["opaque"] != UnscannableReasonMissingPURL || unscannable["mismatched"] != UnscannableReasonMissingPURL {
		t.Fatalf("scannability after bom-ref recovery = %#v", parsed)
	}
	wantEdge := Edge{From: component.PURL, To: "urn:opensca:component:opaque", Relationship: "depends_on"}
	if len(parsed.Document.Edges) != 1 || parsed.Document.Edges[0] != wantEdge {
		t.Fatalf("dependency edge after bom-ref recovery = %#v, want %#v", parsed.Document.Edges, wantEdge)
	}
}

func TestEcosystemForPURL(t *testing.T) {
	tests := []struct {
		name, purl, want string
	}{
		{name: "Go", purl: "pkg:golang/github.com/rs/xid@v1.3.0", want: "Go"},
		{name: "Maven", purl: "pkg:maven/org.example/library@1.2.3", want: "Maven"},
		{name: "unsupported ecosystem", purl: "pkg:unknown/library@1.2.3"},
		{name: "invalid PURL", purl: "not a package URL"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := EcosystemForPURL(test.purl); got != test.want {
				t.Fatalf("EcosystemForPURL(%q) = %q, want %q", test.purl, got, test.want)
			}
		})
	}
}

// TestParseCycloneDXIgnoresLegacyPlatformProperties verifies analyzer evidence survives normalization.
func TestParseCycloneDXIgnoresLegacyPlatformProperties(t *testing.T) {
	data := []byte(`{"bomFormat":"CycloneDX","specVersion":"1.5","version":1,"components":[{"type":"library","name":"versionless","purl":"pkg:npm/versionless","properties":[{"name":"tanspec:source-engine","value":"murphysec"}]},{"type":"library","name":"lodash","version":"4.17.20","purl":"pkg:npm/lodash@4.17.20"}]}`)
	parsed, err := Parse(data, FormatAuto, "inventory.json", 2048, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Unscannable) != 1 || parsed.Unscannable[0].Reason != UnscannableReasonNoVersion || len(parsed.Unscannable[0].SourceEngines) != 0 {
		t.Fatalf("unscannable provenance = %#v", parsed.Unscannable)
	}
}

func TestParseCycloneDXInfersTopLevelDependenciesFromGraph(t *testing.T) {
	data := []byte(`{"bomFormat":"CycloneDX","specVersion":"1.6","version":1,"components":[{"type":"library","name":"direct","bom-ref":"direct","version":"1","purl":"pkg:npm/direct@1"},{"type":"library","name":"indirect","bom-ref":"indirect","version":"2","purl":"pkg:npm/indirect@2"}],"dependencies":[{"ref":"direct","dependsOn":["indirect"]}]}`)
	parsed, err := Parse(data, FormatAuto, "inventory.json", 2048, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Document.Components) != 2 || !parsed.Document.Components[0].Direct || parsed.Document.Components[1].Direct {
		t.Fatalf("dependency directness = %#v", parsed.Document.Components)
	}
}

// TestParseCycloneDXPromotesExternalGraphRoot retains dependency edges with an undeclared project root.
func TestParseCycloneDXPromotesExternalGraphRoot(t *testing.T) {
	data := []byte(`{"bomFormat":"CycloneDX","specVersion":"1.6","version":1,"components":[{"type":"library","name":"direct","bom-ref":"direct","version":"1","purl":"pkg:npm/direct@1"}],"dependencies":[{"ref":"project-root","dependsOn":["direct"]}]}`)
	parsed, err := Parse(data, FormatCycloneDXJSON, "external-root.cdx.json", 2048, 10)
	if err != nil {
		t.Fatal(err)
	}
	wantEdge := Edge{From: "project-root", To: "pkg:npm/direct@1", Relationship: "depends_on"}
	if len(parsed.Document.ProjectComponents) != 1 || parsed.Document.ProjectComponents[0].BOMRef != "project-root" || len(parsed.Document.Components) != 1 || !parsed.Document.Components[0].Direct || len(parsed.Document.Edges) != 1 || parsed.Document.Edges[0] != wantEdge {
		t.Fatalf("external CycloneDX root graph = %#v", parsed.Document)
	}
	encoded, err := MarshalCycloneDX(parsed.Document)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := Parse(encoded, FormatCycloneDXJSON, "external-root-roundtrip.cdx.json", 2048, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(roundTrip.Document.ProjectComponents) != 1 || len(roundTrip.Document.Edges) != 1 || roundTrip.Document.Edges[0] != wantEdge {
		t.Fatalf("external root round trip = %#v", roundTrip.Document)
	}
}

func TestParseRejectsOversizedMismatchedAndUnscannableInputs(t *testing.T) {
	valid := []byte(`{"bomFormat":"CycloneDX","specVersion":"1.5","version":1,"components":[{"type":"library","name":"lodash","version":"4.17.20","purl":"pkg:npm/lodash@4.17.20"}]}`)
	if _, err := Parse(valid, FormatAuto, "inventory.json", 8, 10); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized error = %v", err)
	}
	if _, err := Parse(valid, FormatSPDXJSON, "inventory.json", 1024, 10); !errors.Is(err, ErrUnparsable) {
		t.Fatalf("format mismatch error = %v", err)
	}
	if _, err := Parse(valid, FormatAuto, "inventory.exe", 1024, 10); !errors.Is(err, ErrUnparsable) {
		t.Fatalf("extension error = %v", err)
	}
	noPURL := []byte(`{"bomFormat":"CycloneDX","specVersion":"1.5","version":1,"components":[{"type":"library","name":"unknown"}]}`)
	parsed, err := Parse(noPURL, FormatAuto, "inventory.json", 1024, 10)
	if !errors.Is(err, ErrNoScannableComponent) || parsed.Scannable != 0 {
		t.Fatalf("unscannable result/error = %#v, %v", parsed, err)
	}
}

func TestParseRejectsComponentCountAboveConfiguredLimit(t *testing.T) {
	data := []byte(`{"bomFormat":"CycloneDX","specVersion":"1.5","version":1,"components":[{"type":"library","name":"a","version":"1","purl":"pkg:npm/a@1"},{"type":"library","name":"b","version":"1","purl":"pkg:npm/b@1"}]}`)
	parsed, err := Parse(data, FormatAuto, "inventory.json", 2048, 1)
	if !errors.Is(err, ErrTooManyComponents) {
		t.Fatalf("Parse() error = %v, want %v", err, ErrTooManyComponents)
	}
	if parsed.TotalComponents != 0 {
		t.Fatalf("Parse() partial result = %#v", parsed)
	}
}

func TestParseCycloneDXXMLAndMarshalNormalizedInventory(t *testing.T) {
	data := []byte(`<bom xmlns="http://cyclonedx.org/schema/bom/1.5"><metadata><component type="application" bom-ref="root"><name>root</name><components><component type="library" bom-ref="lib"><name>lib</name><purl>pkg:maven/org.example/lib@1.2.3</purl></component></components></component></metadata><dependencies><dependency ref="root"><dependsOn ref="lib"/></dependency></dependencies></bom>`)
	parsed, err := Parse(data, FormatAuto, "inventory.xml", 2048, 10)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.TotalComponents != 2 || parsed.Scannable != 1 || len(parsed.Document.ProjectComponents) != 1 || len(parsed.Document.Components) != 1 || len(parsed.Document.Edges) != 1 || parsed.Document.Edges[0] != (Edge{From: "root", To: "pkg:maven/org.example/lib@1.2.3", Relationship: "depends_on"}) || !parsed.Document.Components[0].Direct {
		t.Fatalf("CycloneDX XML parse = %#v", parsed)
	}
	encoded, err := MarshalCycloneDX(parsed.Document)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := Parse(encoded, FormatCycloneDXJSON, "round-trip.cdx.json", 2048, 10)
	if err != nil {
		t.Fatal(err)
	}
	if roundTrip.Scannable != 1 || len(roundTrip.Document.ProjectComponents) != 1 || roundTrip.Document.Components[0].PURL != "pkg:maven/org.example/lib@1.2.3" || len(roundTrip.Document.Edges) != 1 {
		t.Fatalf("CycloneDX round trip = %#v", roundTrip)
	}
}

func TestParseSPDXUsesDescribedProjectAsDependencyRoot(t *testing.T) {
	tests := []struct {
		name, format, filename string
		data                   string
	}{
		{
			name: "JSON", format: FormatSPDXJSON, filename: "inventory.spdx.json",
			data: `{"spdxVersion":"SPDX-2.3","packages":[{"SPDXID":"SPDXRef-App","name":"app","versionInfo":"1","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:npm/app@1"}]},{"SPDXID":"SPDXRef-Direct","name":"direct","versionInfo":"1","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:npm/direct@1"}]},{"SPDXID":"SPDXRef-Indirect","name":"indirect","versionInfo":"2","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:npm/indirect@2"}]}],"relationships":[{"spdxElementId":"SPDXRef-DOCUMENT","relationshipType":"DESCRIBES","relatedSpdxElement":"SPDXRef-App"},{"spdxElementId":"SPDXRef-App","relationshipType":"DEPENDS_ON","relatedSpdxElement":"SPDXRef-Direct"},{"spdxElementId":"SPDXRef-Direct","relationshipType":"DEPENDS_ON","relatedSpdxElement":"SPDXRef-Indirect"}]}`,
		},
		{
			name: "tag value", format: FormatSPDXTagValue, filename: "inventory.spdx",
			data: "SPDXVersion: SPDX-2.3\nPackageName: app\nSPDXID: SPDXRef-App\nPackageVersion: 1\nExternalRef: PACKAGE-MANAGER purl pkg:npm/app@1\nPackageName: direct\nSPDXID: SPDXRef-Direct\nPackageVersion: 1\nExternalRef: PACKAGE-MANAGER purl pkg:npm/direct@1\nPackageName: indirect\nSPDXID: SPDXRef-Indirect\nPackageVersion: 2\nExternalRef: PACKAGE-MANAGER purl pkg:npm/indirect@2\nRelationship: SPDXRef-DOCUMENT DESCRIBES SPDXRef-App\nRelationship: SPDXRef-App DEPENDS_ON SPDXRef-Direct\nRelationship: SPDXRef-Direct DEPENDS_ON SPDXRef-Indirect\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := Parse([]byte(test.data), test.format, test.filename, 4096, 10)
			if err != nil {
				t.Fatal(err)
			}
			if len(parsed.Document.ProjectComponents) != 1 || len(parsed.Document.Components) != 2 || !parsed.Document.Components[0].Direct || parsed.Document.Components[1].Direct {
				t.Fatalf("dependency directness = %#v", parsed.Document.Components)
			}
			if parsed.Document.ProjectPURL != "pkg:npm/app@1" {
				t.Fatalf("described project PURL = %q", parsed.Document.ProjectPURL)
			}
		})
	}
}

func TestParseSPDXDescribesVersionlessProjectAndNormalizesEdges(t *testing.T) {
	data := `{"spdxVersion":"SPDX-2.3","packages":[{"SPDXID":"SPDXRef-App","name":"Tube","versionInfo":"","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:golang/Tube"}]},{"SPDXID":"SPDXRef-Direct","name":"direct","versionInfo":"1","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:golang/example.test/direct@1"}]},{"SPDXID":"SPDXRef-Transitive","name":"transitive","versionInfo":"2","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:golang/example.test/transitive@2"}]},{"SPDXID":"SPDXRef-Indirect","name":"indirect","versionInfo":"3","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:golang/example.test/indirect@3"}]}],"relationships":[{"spdxElementId":"SPDXRef-DOCUMENT","relationshipType":"DESCRIBES","relatedSpdxElement":"SPDXRef-App"},{"spdxElementId":"SPDXRef-App","relationshipType":"DEPENDS_ON","relatedSpdxElement":"SPDXRef-Direct"},{"spdxElementId":"SPDXRef-Direct","relationshipType":"DEPENDS_ON","relatedSpdxElement":"SPDXRef-Transitive"}]}`
	parsed, err := Parse([]byte(data), FormatSPDXJSON, "inventory.spdx.json", 8192, 10)
	if err != nil {
		t.Fatal(err)
	}
	document := parsed.Document
	if document.ProjectPURL != "pkg:golang/tube" {
		t.Fatalf("described project PURL = %q, project roots = %#v", document.ProjectPURL, document.ProjectComponents)
	}
	if len(document.ProjectComponents) != 1 || len(document.Components) != 3 {
		t.Fatalf("project/dependency count = %d/%d, want 1/3", len(document.ProjectComponents), len(document.Components))
	}
	direct := make(map[string]bool, len(document.Components))
	for _, component := range document.Components {
		direct[component.PURL] = component.Direct
	}
	if direct[document.ProjectPURL] || !direct["pkg:golang/example.test/direct@1"] || direct["pkg:golang/example.test/transitive@2"] || direct["pkg:golang/example.test/indirect@3"] {
		t.Fatalf("described-root directness = %#v", direct)
	}
	wantEdge := Edge{From: "pkg:golang/example.test/direct@1", To: "pkg:golang/example.test/transitive@2", Relationship: "depends_on"}
	found := false
	for _, edge := range document.Edges {
		if edge == wantEdge {
			found = true
		}
		if strings.HasPrefix(edge.From, "SPDXRef-") || strings.HasPrefix(edge.To, "SPDXRef-") {
			t.Fatalf("SPDX identifier leaked into normalized edge: %#v", edge)
		}
	}
	if !found {
		t.Fatalf("normalized package dependency edge %#v missing from %#v", wantEdge, document.Edges)
	}
	wantRootEdge := Edge{From: document.ProjectPURL, To: "pkg:golang/example.test/direct@1", Relationship: "depends_on"}
	for _, edge := range document.Edges {
		if edge == wantRootEdge {
			return
		}
	}
	t.Fatalf("project-to-direct edge %#v missing from %#v", wantRootEdge, document.Edges)
}

// TestParseAndExportMultipleProjectRoots verifies SPDX roots, scope and CycloneDX graph round trips.
func TestParseAndExportMultipleProjectRoots(t *testing.T) {
	data := `{"spdxVersion":"SPDX-2.3","packages":[{"SPDXID":"SPDXRef-AppA","name":"module-a","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:golang/example.test/module-a"}]},{"SPDXID":"SPDXRef-AppB","name":"module-b","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:golang/example.test/module-b"}]},{"SPDXID":"SPDXRef-DirectA","name":"direct-a","versionInfo":"1.0","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:golang/example.test/direct-a@1.0"}]},{"SPDXID":"SPDXRef-DirectB","name":"direct-b","versionInfo":"2.0","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:golang/example.test/direct-b@2.0"}]},{"SPDXID":"SPDXRef-Transitive","name":"transitive","versionInfo":"3.0","externalRefs":[{"referenceType":"purl","referenceLocator":"pkg:golang/example.test/transitive@3.0"}]}],"relationships":[{"spdxElementId":"SPDXRef-DOCUMENT","relationshipType":"DESCRIBES","relatedSpdxElement":"SPDXRef-AppA"},{"spdxElementId":"SPDXRef-DOCUMENT","relationshipType":"DESCRIBES","relatedSpdxElement":"SPDXRef-AppB"},{"spdxElementId":"SPDXRef-AppA","relationshipType":"DEPENDS_ON","relatedSpdxElement":"SPDXRef-DirectA"},{"spdxElementId":"SPDXRef-AppB","relationshipType":"DEPENDS_ON","relatedSpdxElement":"SPDXRef-DirectB"},{"spdxElementId":"SPDXRef-DirectA","relationshipType":"DEPENDS_ON","relatedSpdxElement":"SPDXRef-Transitive"}]}`
	parsed, err := Parse([]byte(data), FormatSPDXJSON, "multi.spdx.json", 8192, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse([]byte(data), FormatSPDXJSON, "multi.spdx.json", 8192, 4); !errors.Is(err, ErrTooManyComponents) {
		t.Fatalf("component limit did not include project roots: %v", err)
	}
	document := parsed.Document
	if document.ProjectPURL != "" || len(document.ProjectComponents) != 2 || len(document.Components) != 3 {
		t.Fatalf("multi-module roots/inventory = %#v", document)
	}
	direct := make(map[string]bool, len(document.Components))
	for _, component := range document.Components {
		direct[component.PURL] = component.Direct
	}
	if !direct["pkg:golang/example.test/direct-a@1.0"] || !direct["pkg:golang/example.test/direct-b@2.0"] || direct["pkg:golang/example.test/transitive@3.0"] {
		t.Fatalf("multi-root dependency scopes = %#v", direct)
	}
	wantEdges := map[Edge]bool{
		{From: "pkg:golang/example.test/module-a", To: "pkg:golang/example.test/direct-a@1.0", Relationship: "depends_on"}:       true,
		{From: "pkg:golang/example.test/module-b", To: "pkg:golang/example.test/direct-b@2.0", Relationship: "depends_on"}:       true,
		{From: "pkg:golang/example.test/direct-a@1.0", To: "pkg:golang/example.test/transitive@3.0", Relationship: "depends_on"}: true,
	}
	for _, edge := range document.Edges {
		delete(wantEdges, edge)
	}
	if len(wantEdges) != 0 {
		t.Fatalf("missing multi-root relationships: %#v", wantEdges)
	}

	encoded, err := MarshalCycloneDX(document)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := Parse(encoded, FormatCycloneDXJSON, "multi.cdx.json", 8192, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(roundTrip.Document.ProjectComponents) != 2 || len(roundTrip.Document.Components) != 3 || len(roundTrip.Document.Edges) != len(document.Edges) {
		t.Fatalf("CycloneDX round trip lost project graph: %#v", roundTrip.Document)
	}
	for _, edge := range document.Edges {
		found := false
		for _, actual := range roundTrip.Document.Edges {
			if actual == edge {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("CycloneDX round trip lost edge %#v", edge)
		}
	}
	matching := ForMatching(roundTrip.Document)
	if len(matching.Components) != 3 || len(matching.ProjectComponents) != 2 || len(matching.Edges) != 3 {
		t.Fatalf("matching inventory lost dependencies or root edges: %#v", matching)
	}
}

func TestParseSPDXJSONAndTagValuePreservesDirectRelationships(t *testing.T) {
	tests := []struct {
		name, format, filename string
		data                   string
	}{
		{
			name: "JSON", format: FormatSPDXJSON, filename: "inventory.spdx.json",
			data: `{"spdxVersion":"SPDX-2.3","creationInfo":{"created":"2026-10-28T00:00:00Z"},"packages":[{"SPDXID":"SPDXRef-A","name":"a","versionInfo":"1.0","externalRefs":[{"referenceCategory":"PACKAGE-MANAGER","referenceType":"purl","referenceLocator":"pkg:npm/a@1.0"}]}],"relationships":[{"spdxElementId":"SPDXRef-DOCUMENT","relationshipType":"DEPENDS_ON","relatedSpdxElement":"SPDXRef-A"}]}`,
		},
		{
			name: "tag value", format: FormatSPDXTagValue, filename: "inventory.spdx",
			data: "SPDXVersion: SPDX-2.3\nPackageName: a\nSPDXID: SPDXRef-A\nPackageVersion: 1.0\nExternalRef: PACKAGE-MANAGER purl pkg:npm/a@1.0\nRelationship: SPDXRef-DOCUMENT DEPENDS_ON SPDXRef-A\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := Parse([]byte(test.data), test.format, test.filename, 2048, 10)
			if err != nil {
				t.Fatal(err)
			}
			if parsed.TotalComponents != 2 || parsed.Scannable != 1 || len(parsed.Document.ProjectComponents) != 1 || len(parsed.Document.Edges) != 1 || parsed.Document.Edges[0].From != "SPDXRef-DOCUMENT" || !parsed.Document.Components[0].Direct || parsed.Document.Components[0].PURL != "pkg:npm/a@1.0" {
				t.Fatalf("SPDX parse = %#v", parsed)
			}
		})
	}
}

func TestParseMapsSupportedPackageURLTypes(t *testing.T) {
	tests := []struct{ purl, ecosystem string }{
		{"pkg:golang/example.com/a@1", "Go"}, {"pkg:maven/org.example/a@1", "Maven"},
		{"pkg:npm/a@1", "npm"}, {"pkg:pypi/a@1", "PyPI"}, {"pkg:cargo/a@1", "crates.io"},
		{"pkg:gem/a@1", "RubyGems"}, {"pkg:nuget/a@1", "NuGet"}, {"pkg:composer/a@1", "Packagist"},
		{"pkg:hex/a@1", "Hex"}, {"pkg:pub/a@1", "Pub"}, {"pkg:swift/a@1", "SwiftURL"},
		{"pkg:deb/debian/a@1", "Debian"}, {"pkg:apk/alpine/a@1", "Alpine"}, {"pkg:unknown/a@1", ""},
	}
	for _, test := range tests {
		t.Run(test.purl, func(t *testing.T) {
			data := []byte(`{"bomFormat":"CycloneDX","specVersion":"1.5","version":1,"components":[{"type":"library","name":"a","version":"1","purl":"` + test.purl + `"}]}`)
			parsed, err := Parse(data, FormatAuto, "inventory.json", 1024, 1)
			if err == nil && parsed.Document.Components[0].Ecosystem != test.ecosystem {
				t.Fatalf("ecosystem = %q, want %q", parsed.Document.Components[0].Ecosystem, test.ecosystem)
			}
			if test.ecosystem == "" && err == nil {
				t.Fatal("unsupported ecosystem unexpectedly scannable")
			}
		})
	}
}
