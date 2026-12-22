package inventory

import "testing"

func TestMarshalRejectsDanglingReferences(t *testing.T) {
	_, err := Marshal(Document{Nodes: []Node{{ID: "missing-component", ComponentID: "absent"}}})
	if err == nil {
		t.Fatal("invalid graph was serialized for publication")
	}
}

func TestProjectSeparationPreservesConsumedOccurrencesAndDeclarations(t *testing.T) {
	module := Component{Name: "common", PURL: "pkg:maven/fixture/common@1", BOMRef: "source-common"}
	module.ID = ComponentID(module, Origin{})
	consumed := module
	consumed.BOMRef = "consumed-common"
	consumed.Declarations = []Declaration{{ID: "declared-common", NodeID: "consumed", Version: "[1,2)"}}
	document := Document{
		ProjectComponents: []Component{module}, Components: []Component{consumed},
		Nodes:     []Node{{ID: "source", ComponentID: module.ID, Project: true}, {ID: "consumed", ComponentID: module.ID}},
		Relations: []Relation{{ID: "edge", From: "source", To: "consumed", DeclarationIDs: []string{"declared-common"}}},
	}
	got := Normalize(document)
	if len(got.Components) != 0 || len(got.ProjectComponents) != 1 || len(got.ProjectComponents[0].Declarations) != 1 {
		t.Fatalf("project facts were discarded or duplicated: %+v", got)
	}
	if got.Nodes[1].Project {
		t.Fatal("consumed module was promoted to a source project occurrence")
	}
	if err := ValidateReferences(got); err != nil {
		t.Fatal(err)
	}
	if len(document.Components) != 1 || len(document.ProjectComponents[0].Declarations) != 0 {
		t.Fatal("project separation changed its input")
	}
	results := Results{}
	for _, id := range []string{"cli", "sdk"} {
		results[id] = Result{Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: id}, Document: got}
	}
	merged := Merge(results)
	if err := ValidateReferences(merged); err != nil {
		t.Fatal(err)
	}
	if len(merged.ProjectComponents[0].Declarations) != 2 {
		t.Fatal("duplicate module roots lost an analyzer's declarations")
	}
	data, err := Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Unmarshal(data); err != nil {
		t.Fatal(err)
	}
}

func TestProjectSeparationRespectsComponentContext(t *testing.T) {
	root := Component{PURL: "pkg:nuget/common@1", Context: map[string]string{"framework": "net8.0"}}
	other := Component{PURL: root.PURL, Version: "1", Ecosystem: "NuGet", Context: map[string]string{"framework": "net6.0"}}
	got := Normalize(Document{ProjectComponents: []Component{root}, Components: []Component{other}})
	if len(got.Components) != 1 || got.Components[0].Context["framework"] != "net6.0" {
		t.Fatal("a different framework was removed as a project")
	}
	if len(ForMatching(got).Components) != 1 {
		t.Fatal("a different framework was removed from matching")
	}
}
