package sbom

import (
	"bytes"
	"encoding/json"
	"github.com/winezer0/scago/inventory"
	"testing"
)

// TestVersionEvidenceRoundTrip verifies both scanner interchange formats.
func TestVersionEvidenceRoundTrip(t *testing.T) {
	want := Component{Name: "example", PURL: "pkg:npm/example@1.1", Version: "1.1", DeclaredVersion: ">1.0 <2.0", VersionSource: "published_endpoint", Direct: true}
	data, err := MarshalCycloneDX(Document{Components: []Component{want}})
	if err != nil {
		t.Fatal(err)
	}
	cdx, err := parseCycloneDXJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("tanspec:")) {
		t.Fatal("platform properties escaped into standard export")
	}
	internal, _ := inventory.Marshal(Document{Components: []Component{want}})
	restored, err := inventory.Unmarshal(internal)
	if err != nil || restored.Components[0].DeclaredVersion != want.DeclaredVersion {
		t.Fatalf("internal evidence lost: %v", err)
	}
	comment, _ := json.Marshal(map[string]string{"declared_version": want.DeclaredVersion, "version_source": want.VersionSource})
	spdxData, _ := json.Marshal(map[string]any{"packages": []any{map[string]any{"SPDXID": "SPDXRef-example", "name": want.Name, "versionInfo": want.Version, "comment": string(comment), "externalRefs": []any{map[string]string{"referenceType": "purl", "referenceLocator": want.PURL}}}}})
	spdx, err := parseSPDXJSON(spdxData)
	if err != nil {
		t.Fatal(err)
	}
	xml, err := parseCycloneDXXML([]byte(`<bom xmlns="http://cyclonedx.org/schema/bom/1.6"><components><component type="library"><name>example</name><version>1.1</version><purl>pkg:npm/example@1.1</purl><properties><property name="tanspec:declared-version">&gt;1.0 &lt;2.0</property><property name="tanspec:version-source">published_endpoint</property></properties></component></components></bom>`))
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range []Document{cdx, spdx, xml} {
		if len(doc.Components) != 1 {
			t.Fatalf("document=%#v", doc)
		}
		got := doc.Components[0]
		if got.DeclaredVersion != "" || got.VersionSource != "" || got.Version != want.Version || got.PURL != want.PURL {
			t.Fatalf("component=%#v", got)
		}
	}
}

// TestMergeVersionEvidencePrefersActual retains usable provenance across engines.
func TestMergeVersionEvidencePrefersActual(t *testing.T) {
	item := Component{DeclaredVersion: ">1.0 <2.0", VersionSource: "boundary_fallback"}
	MergeVersionEvidence(&item, Component{VersionSource: "actual"})
	if item.VersionSource != "actual" || item.DeclaredVersion != ">1.0 <2.0" {
		t.Fatalf("evidence=%#v", item)
	}
	MergeVersionEvidence(&item, Component{VersionSource: "published_endpoint"})
	if item.VersionSource != "actual" {
		t.Fatalf("downgraded evidence=%#v", item)
	}
}

func TestMergeVersionEvidenceRetainsResolvedGraph(t *testing.T) {
	for _, other := range []string{"declared_exact", "published_endpoint", "boundary_fallback", "unresolved"} {
		t.Run(other, func(t *testing.T) {
			item := Component{VersionSource: other}
			MergeVersionEvidence(&item, Component{VersionSource: VersionSourceResolved})
			MergeVersionEvidence(&item, Component{VersionSource: other})
			if item.VersionSource != VersionSourceResolved {
				t.Fatalf("resolved graph evidence lost: %+v", item)
			}
			MergeVersionEvidence(&item, Component{VersionSource: "actual"})
			if item.VersionSource != "actual" {
				t.Fatalf("actual evidence lost: %+v", item)
			}
		})
	}
}
