package inventory

import "testing"

func TestLinkedResolutionSurvivesOriginMergeAndJSON(t *testing.T) {
	component := Component{Name: "library", PURL: "pkg:maven/fixture/library", Declarations: []Declaration{{ID: "d", NodeID: "n", Version: "[1,3)"}}}
	component.ID = ComponentID(component, Origin{})
	document := Document{Components: []Component{component}, Nodes: []Node{{ID: "n", OriginalRef: "native", ComponentID: component.ID}}, Decisions: []Decision{{Kind: DecisionMediation, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "[1,3)", Effective: "2"}}}
	results := Results{}
	for _, analyzer := range []string{"first", "second"} {
		results[analyzer] = Result{Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: analyzer}, Document: document}
	}
	merged := Merge(results)
	data, err := Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	resolved := DeclarationResolutions(got)
	if len(resolved) != 2 || len(got.Components[0].Declarations) != 2 {
		t.Fatalf("lost independent decisions: %+v", got)
	}
	for _, value := range resolved {
		if value.Version != "2" || value.Conflict || len(value.DecisionIDs) != 1 {
			t.Fatalf("resolution=%+v", value)
		}
	}
}

func TestResolutionRejectsAmbiguousOrUnlinkedEvidence(t *testing.T) {
	for _, tc := range []struct {
		name               string
		decisions          []Decision
		count              int
		conflict, excluded bool
	}{
		{"unlinked", []Decision{{Kind: DecisionMediation, Original: "[1,3)", Effective: "2"}}, 0, false, false},
		{"other module", []Decision{{Kind: DecisionMediation, NodeID: "other", DeclarationIDs: []string{"d"}, Original: "[1,3)", Effective: "2"}}, 1, true, false},
		{"conflicting", []Decision{{Kind: DecisionMediation, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "[1,3)", Effective: "2"}, {Kind: DecisionOverride, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "[1,3)", Effective: "3"}}, 1, true, false},
		{"excluded", []Decision{{Kind: DecisionExclusion, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "[1,3)"}}, 1, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := Normalize(Document{Components: []Component{{PURL: "pkg:maven/fixture/library", Declarations: []Declaration{{ID: "d", NodeID: "n", Version: "[1,3)"}}}}, Decisions: tc.decisions})
			got := DeclarationResolutions(doc)
			if len(got) != tc.count || got["d"].Conflict != tc.conflict || got["d"].Excluded != tc.excluded {
				t.Fatalf("resolutions=%+v", got)
			}
		})
	}
}
