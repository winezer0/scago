package inventory

import (
	"encoding/json"
	"testing"
)

func TestIncomingDeclarationScopeUsesParentEdge(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		scope                              Scope
		unknown, tool, unlinked, directGap bool
		keep                               bool
	}{
		{name: "transitive", scope: Scope{DirectOnly: true}},
		{name: "tool", scope: Scope{ExcludeTools: true}, tool: true},
		{name: "direct-gap", scope: Scope{DirectOnly: true}, directGap: true, keep: true},
		{name: "unknown-parent-path", scope: Scope{DirectOnly: true}, unknown: true, keep: true},
		{name: "unknown-declaration-edge", scope: Scope{DirectOnly: true}, unlinked: true, keep: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := Component{ID: "root", Name: "project"}
			parent := Component{ID: "parent", Name: "parent", PURL: "pkg:npm/parent@1.0.0", Ecosystem: "npm", Version: "1.0.0"}
			target := Component{ID: "target", Name: "target", PURL: "pkg:npm/target@1.0.0", Ecosystem: "npm", Version: "1.0.0", Declarations: []Declaration{
				{ID: "good", NodeID: "target-node", Version: "^1"}, {ID: "gap", NodeID: "target-node", Version: "^2"},
			}}
			doc := Document{ProjectComponents: []Component{root}, Components: []Component{parent, target}, Nodes: []Node{
				{ID: "root-node", OriginalRef: "root", ComponentID: root.ID, Project: true},
				{ID: "parent-node", OriginalRef: "parent", ComponentID: parent.ID},
				{ID: "target-node", OriginalRef: "target", ComponentID: target.ID},
			}}
			if tc.tool {
				doc.Nodes[1].Purpose = PurposeBuildTool
			}
			if !tc.unknown {
				doc.Relations = append(doc.Relations, Dependency("root-node", "parent-node"))
			}
			a, b := Dependency("root-node", "target-node"), Dependency("parent-node", "target-node")
			a.DeclarationIDs = []string{"good"}
			if tc.directGap {
				a.DeclarationIDs = append(a.DeclarationIDs, "gap")
			} else if !tc.unlinked {
				b.DeclarationIDs = []string{"gap"}
			}
			doc.Relations = append(doc.Relations, a, b)
			doc.Diagnostics = []Diagnostic{{Code: "gap", Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{{NodeRef: "target-node", DeclarationRef: "gap"}}}}
			doc.Decisions = []Decision{{Kind: DecisionMediation, NodeID: "target-node", DeclarationIDs: []string{"gap"}, Original: "^2", Effective: "1.0.0"}}
			r, err := NewResult(doc, Execution{Status: StatusComplete})
			if err != nil {
				t.Fatal(err)
			}
			r.Diagnostics = append([]Diagnostic(nil), r.Document.Diagnostics...)
			r.Diagnostics[0].Code = "gap-task"
			r, err = r.WithOrigin(Origin{Kind: OriginAnalyzer, AnalyzerID: "scope-incoming", RunID: tc.name})
			if err != nil {
				t.Fatal(err)
			}
			view, err := r.ForScope(tc.scope)
			if err != nil {
				t.Fatal(err)
			}
			gapPresent := false
			for _, c := range view.Document.Components {
				if !tc.keep && c.Name == "target" && c.DeclaredVersion != "^1" {
					t.Fatal("summary does not describe remaining direct declaration")
				}
				for _, d := range c.Declarations {
					gapPresent = gapPresent || d.Version == "^2"
				}
			}
			if gapPresent != tc.keep || (view.Status == StatusPartial) != tc.keep || (len(view.Diagnostics) == 1) != tc.keep || (len(view.Document.Decisions) == 1) != tc.keep {
				t.Fatalf("gap=%t status=%s keep=%t", gapPresent, view.Status, tc.keep)
			}
			if err = view.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestScopeDoesNotRestoreExcludedDeclarationsFromSummary(t *testing.T) {
	for _, development := range []bool{false, true} {
		name := "incoming"
		if development {
			name = "development"
		}
		t.Run(name, func(t *testing.T) {
			declaration := Declaration{ID: "excluded", NodeID: "secondary", Version: "^2"}
			if development {
				declaration.Scope = ScopeDevelopment
			} else {
				declaration.NodeID = "target"
			}
			component := Component{ID: "library", PURL: "pkg:npm/library@1.0.0", Name: "library", Version: "1.0.0", Ecosystem: "npm", DeclaredVersion: "^2", Declarations: []Declaration{declaration}}
			doc := Document{ProjectComponents: []Component{{ID: "root", Name: "root"}}, Components: []Component{component}, Nodes: []Node{
				{ID: "root-node", OriginalRef: "root", ComponentID: "root", Project: true},
				{ID: "target", OriginalRef: "target", ComponentID: component.ID},
				{ID: "secondary", OriginalRef: "secondary", ComponentID: component.ID},
			}}
			a, b := Dependency("root-node", "target"), Dependency("secondary", "target")
			if development {
				b = Dependency("root-node", "secondary")
			}
			b.DeclarationIDs = []string{declaration.ID}
			doc.Relations = []Relation{a, b}
			if !development {
				doc.Relations = append(doc.Relations, Dependency("root-node", "secondary"))
			}
			r, err := NewResult(doc, Execution{Status: StatusComplete})
			if err != nil {
				t.Fatal(err)
			}
			view, err := r.ForScope(Scope{ExcludeDev: development, DirectOnly: !development})
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(view)
			if err != nil {
				t.Fatal(err)
			}
			var read Result
			if err = json.Unmarshal(data, &read); err != nil {
				t.Fatal(err)
			}
			if len(read.Document.Components) != 1 || len(read.Document.Components[0].Declarations) != 0 || read.Document.Components[0].DeclaredVersion != "" {
				t.Fatal("excluded declaration restored from package summary")
			}
		})
	}
}
