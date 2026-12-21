package sbom

import (
	"reflect"
	"testing"
)

func TestModuleGraphSurvivesConsumption(t *testing.T) {
	a, b, dep := "pkg:npm/module-a@1", "pkg:npm/module-b@1", "pkg:npm/library@1"
	doc := Document{ProjectComponents: []Component{{PURL: a}, {PURL: b}}, Components: []Component{{PURL: dep, Version: "1", Ecosystem: "npm"}}, Edges: []Edge{{From: a, To: b}, {From: b, To: dep}}}
	got := ForMatching(doc)
	want := []Edge{{From: "pkg:npm/module-a", To: "pkg:npm/module-b"}, {From: "pkg:npm/module-b", To: dep}}
	if !reflect.DeepEqual(got.Edges, want) {
		t.Fatalf("edges = %#v", got.Edges)
	}
	if doc.Edges[0].To != b {
		t.Fatal("input graph mutated")
	}
}

func TestNormalizeEdgesPreservesEvidence(t *testing.T) {
	input := []Edge{{From: "b", To: "unknown"}, {From: "a", To: "b"}, {From: "a", To: "b"}}
	want := []Edge{{From: "a", To: "b"}, {From: "b", To: "unknown"}}
	if got := NormalizeEdges(input); !reflect.DeepEqual(got, want) {
		t.Fatalf("edges = %#v", got)
	}
	if input[0].From != "b" {
		t.Fatal("input order mutated")
	}
}

func TestSPDXDocumentEdgesDoNotInventModuleOwnership(t *testing.T) {
	for _, owned := range []bool{false, true} {
		t.Run(map[bool]string{false: "unassigned", true: "explicit module"}[owned], func(t *testing.T) {
			doc := Document{Components: []Component{{PURL: "pkg:npm/a@1"}, {PURL: "pkg:npm/b@1"}, {PURL: "pkg:npm/lib@1"}}}
			rels := []spdxRelationship{{from: spdxDocumentRef, kind: "DESCRIBES", to: "a"}, {from: spdxDocumentRef, kind: "DESCRIBES", to: "b"}, {from: spdxDocumentRef, kind: "DEPENDS_ON", to: "lib"}}
			from := spdxDocumentRef
			if owned {
				rels = append(rels, spdxRelationship{from: "a", kind: "DEPENDS_ON", to: "lib"})
				from = "pkg:npm/a@1"
			}
			applySPDXRelationships(&doc, map[string]int{"a": 0, "b": 1, "lib": 2}, rels)
			want := []Edge{{From: from, To: "pkg:npm/lib@1", Relationship: RelationshipDependsOn}}
			if !reflect.DeepEqual(doc.Edges, want) {
				t.Fatalf("invented ownership: %#v", doc.Edges)
			}
			if !owned && len(doc.ProjectComponents) != 3 {
				t.Fatal("missing document root")
			}
			encoded, err := MarshalCycloneDX(doc)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := Parse(encoded, FormatCycloneDXJSON, "", 8192, 20)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(parsed.Document.Edges, want) {
				t.Fatalf("round trip edges: %#v", parsed.Document.Edges)
			}
		})
	}
}

func TestSPDXSourceModuleAndConsumedArtifactKeepDirectness(t *testing.T) {
	root := "pkg:maven/fixture/common@1"
	server := "pkg:maven/fixture/server@1"
	leaf := func(version string) Component {
		return Component{PURL: "pkg:maven/fixture/library@" + version, Version: version, Ecosystem: "Maven"}
	}
	doc := Document{Components: []Component{{PURL: root}, {PURL: server}, {PURL: root}, leaf("1"), leaf("2")}}
	relationships := []spdxRelationship{
		{from: spdxDocumentRef, kind: "DESCRIBES", to: "source-common"},
		{from: spdxDocumentRef, kind: "DESCRIBES", to: "source-server"},
		{from: "source-common", kind: "DEPENDS_ON", to: "declared-library"},
		{from: "source-server", kind: "DEPENDS_ON", to: "consumed-common"},
		{from: "consumed-common", kind: "DEPENDS_ON", to: "managed-library"},
	}
	applySPDXRelationships(&doc, map[string]int{"source-common": 0, "source-server": 1, "consumed-common": 2, "declared-library": 3, "managed-library": 4}, relationships)
	doc = ForMatching(doc)
	if len(doc.ProjectComponents) != 2 || len(doc.Components) != 2 || len(doc.Edges) != 3 {
		t.Fatalf("module graph lost source/consumer evidence: %+v", doc)
	}
	for _, component := range doc.Components {
		if component.Direct != (component.Version == "1") {
			t.Fatalf("consumer mediation changed source declaration directness: %+v", component)
		}
	}
}
