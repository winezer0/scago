package sbom

import (
	"reflect"
	"testing"
)

// TestForMatchingKeepsOnlyVersionedIdentitiesAndTheirEdges verifies inventory isolation.
func TestForMatchingKeepsOnlyVersionedIdentitiesAndTheirEdges(t *testing.T) {
	known := Component{Name: "known", PURL: "pkg:pypi/known@1.0", Version: "1.0", Ecosystem: "PyPI"}
	other := Component{Name: "other", PURL: "pkg:pypi/other@2.0", Version: "2.0", Ecosystem: "PyPI"}
	unknown := Component{Name: "unknown", PURL: "pkg:pypi/unknown", Ecosystem: "PyPI"}
	unversionedGo := Component{Name: "unversioned-go", PURL: "pkg:golang/example.com/mod", Ecosystem: "Go"}
	edge := Edge{From: known.PURL, To: other.PURL, Relationship: "depends_on"}
	doc := Document{Components: []Component{known, other, unknown, unversionedGo, {Name: "missing", Version: "1"}, {PURL: "pkg:unknown/a@1", Version: "1"}},
		Edges: []Edge{edge, {From: known.PURL, To: unknown.PURL}}}
	got := ForMatching(doc)
	if !reflect.DeepEqual(got.Components, []Component{known, other}) || !reflect.DeepEqual(got.Edges, []Edge{edge}) {
		t.Fatalf("matching inventory = %#v", got)
	}
	if len(doc.Components) != 6 || len(doc.Edges) != 2 {
		t.Fatal("original inventory was modified")
	}
}

// TestForMatchingExcludesVersionedProjectRootsAndKeepsRootEdges protects matcher scope and graph shape.
func TestForMatchingExcludesVersionedProjectRootsAndKeepsRootEdges(t *testing.T) {
	root := Component{PURL: "pkg:golang/example.test/app@v1.0.0", Name: "app", Version: "v1.0.0", Ecosystem: "Go"}
	direct := Component{PURL: "pkg:golang/example.test/direct@v1.0.0", Name: "direct", Version: "v1.0.0", Ecosystem: "Go"}
	transitive := Component{PURL: "pkg:golang/example.test/transitive@v2.0.0", Name: "transitive", Version: "v2.0.0", Ecosystem: "Go"}
	rootWithoutVersion := Component{Name: "second module", BOMRef: "module-b"}
	secondDirect := Component{PURL: "pkg:golang/example.test/second-direct@v1.0.0", Version: "v1.0.0", Ecosystem: "Go"}
	document := Document{
		ProjectComponents: []Component{root, rootWithoutVersion},
		Components:        []Component{root, direct, transitive, secondDirect},
		Edges: []Edge{
			{From: root.PURL, To: direct.PURL, Relationship: "depends_on"},
			{From: "module-b", To: secondDirect.PURL, Relationship: "depends_on"},
			{From: direct.PURL, To: transitive.PURL, Relationship: "depends_on"},
		},
	}
	got := ForMatching(document)
	if len(got.Components) != 3 || got.Components[0].PURL != direct.PURL || got.Components[1].PURL != transitive.PURL || got.Components[2].PURL != secondDirect.PURL {
		t.Fatalf("matched components include project roots: %#v", got.Components)
	}
	if got.ProjectComponents[0].Version != "" || got.ProjectComponents[0].PURL != "pkg:golang/example.test/app" {
		t.Fatalf("matching project root remains versioned: %#v", got.ProjectComponents[0])
	}
	wantEdges := []Edge{
		{From: "pkg:golang/example.test/app", To: direct.PURL, Relationship: "depends_on"},
		{From: "module-b", To: secondDirect.PURL, Relationship: "depends_on"},
		{From: direct.PURL, To: transitive.PURL, Relationship: "depends_on"},
	}
	if !reflect.DeepEqual(got.Edges, wantEdges) {
		t.Fatalf("matching graph = %#v, want %#v", got.Edges, wantEdges)
	}
	if len(document.Components) != 4 || document.ProjectComponents[0].Version != "v1.0.0" {
		t.Fatal("matching inventory mutated the stored scan result")
	}
}
