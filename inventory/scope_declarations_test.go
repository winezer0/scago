package inventory

import (
	"encoding/json"
	"testing"
)

func TestScopeStandaloneDeclarationsFollowOwnerAndScope(t *testing.T) {
	for _, tc := range []struct {
		name, owner, declarationScope string
		scope                         Scope
		keep                          bool
	}{
		{"root-missing", "root", "", Scope{DirectOnly: true}, true},
		{"root-development", "root", ScopeDevelopment, Scope{ExcludeDev: true}, false},
		{"direct-owner", "direct", "", Scope{DirectOnly: true}, false},
		{"transitive-owner", "transitive", "", Scope{DirectOnly: true}, false},
		{"unknown-path", "unlocated", "", Scope{DirectOnly: true}, true},
		{"unknown-owner", "", "", Scope{DirectOnly: true}, true},
		{"tool-owner", "tool", "", Scope{ExcludeTools: true}, false},
		{"unfiltered", "direct", "", Scope{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Declaration{ID: "unresolved", NodeID: tc.owner, Version: "^1", SubjectPURL: "pkg:npm/missing", Scope: tc.declarationScope, Disposition: DeclarationNotPropagated, Reason: "not-installed"}
			issue := Diagnostic{Code: "missing", Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{{DeclarationRef: d.ID}}}
			// A redundant owner reference must not keep a removed declaration's
			// diagnostic alive merely because the project node itself survives.
			ownerIssue := issue
			ownerIssue.Code = "missing-owner"
			ownerIssue.Occurrences = []DiagnosticOccurrence{{DeclarationRef: d.ID, NodeRef: tc.owner}}
			c := Component{ID: "c", Name: "known", PURL: "pkg:npm/known@1.0.0", Ecosystem: "npm", Version: "1.0.0"}
			doc := Document{Components: []Component{c}, Nodes: []Node{
				{ID: "root", ComponentID: c.ID, Project: true}, {ID: "direct", ComponentID: c.ID},
				{ID: "transitive", ComponentID: c.ID}, {ID: "tool", ComponentID: c.ID, Purpose: PurposeBuildTool},
			}, Relations: []Relation{Dependency("root", "direct"), Dependency("direct", "transitive"), Dependency("root", "tool")}, Declarations: []Declaration{d}, Diagnostics: []Diagnostic{issue, ownerIssue}}
			if tc.owner == "unlocated" {
				doc.Nodes = append(doc.Nodes, Node{ID: "unlocated", ComponentID: c.ID})
			}
			for i := range doc.Nodes {
				doc.Nodes[i].OriginalRef = doc.Nodes[i].ID
			}
			r, err := NewResult(doc, Execution{Status: StatusComplete})
			if err != nil {
				t.Fatal(err)
			}
			// Both diagnostic layers must survive identity rebinding and JSON IO,
			// and follow the declaration rather than its always-retained root.
			r.Diagnostics = append([]Diagnostic(nil), r.Document.Diagnostics[:1]...)
			r.Diagnostics[0].Code = "missing-task"
			r, err = r.WithOrigin(Origin{Kind: OriginAnalyzer, AnalyzerID: "scope-test", RunID: tc.name})
			if err != nil {
				t.Fatal(err)
			}
			before, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			var read Result
			if err = json.Unmarshal(before, &read); err != nil {
				t.Fatal(err)
			}
			view, err := read.ForScope(tc.scope)
			if err != nil {
				t.Fatal(err)
			}
			hasMissing := false
			for _, diagnostic := range view.Document.Diagnostics {
				hasMissing = hasMissing || diagnostic.Code == "missing"
			}
			if (len(view.Document.Declarations) == 1) != tc.keep || (view.Status == StatusPartial) != tc.keep || (len(view.Diagnostics) == 1) != tc.keep || hasMissing != tc.keep {
				t.Fatalf("status=%s declarations=%d diagnostics=%d/%d keep=%t", view.Status, len(view.Document.Declarations), len(view.Diagnostics), len(view.Document.Diagnostics), tc.keep)
			}
			if err = view.Validate(); err != nil {
				t.Fatal(err)
			}
			after, _ := json.Marshal(r)
			if string(before) != string(after) {
				t.Fatal("projection mutated source")
			}
		})
	}
}
