package inventory

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSourceEvidenceSurvivesJSONAndMerge(t *testing.T) {
	line := 3
	ref := Reference{Kind: EvidenceSourceImport, OriginalName: "MySQLdb", VersionReason: VersionNotDeclared, Location: &Location{Path: "main.py", Line: &line, LineBase: 1, ColumnBase: -1}}
	document := Normalize(Document{Components: []Component{{PURL: "pkg:pypi/mysqldb", Name: "MySQLdb", Evidence: []Reference{ref}, Declarations: []Declaration{{Evidence: []Reference{ref}}}}}})
	data, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	var reread Document
	if err = json.Unmarshal(data, &reread); err != nil {
		t.Fatal(err)
	}
	got := reread.Components[0].Declarations[0].Evidence[0]
	if got.Kind != EvidenceSourceImport || got.OriginalName != "MySQLdb" || got.VersionReason != VersionNotDeclared || got.Location.Line == nil || *got.Location.Line != 3 {
		t.Fatalf("source evidence lost: %+v", got)
	}
	component := reread.Components[0]
	MergeComponentEvidence(&component, reread.Components[0])
	if len(component.Evidence) != 1 {
		t.Fatal("identical source duplicated")
	}
}

func TestMergeExecutionEvidence(t *testing.T) {
	const path = "workspace/pnpm-lock.yaml/perfect-debounce@1.0.0"
	origin := Origin{Kind: OriginAnalyzer, AnalyzerID: "opensca-local", RunID: "task/1/opensca-local", InputSnapshot: "snapshot"}
	for _, tc := range []struct {
		name       string
		references []Reference
		want       int
	}{
		{name: "missing native evidence", want: 1},
		{name: "one located occurrence", references: []Reference{{NodeID: "0/60/6/6", Location: &Location{Path: path, LineBase: -1, ColumnBase: -1}}}, want: 1},
		{name: "distinct occurrences at same path", references: []Reference{
			{NodeID: "0/60/6/6", Location: &Location{Path: path, LineBase: -1, ColumnBase: -1}},
			{NodeID: "0/60/1/4", Location: &Location{Path: path, LineBase: -1, ColumnBase: -1}},
		}, want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			component := Component{Name: "perfect-debounce", PURL: "pkg:npm/perfect-debounce@1.0.0", Version: "1.0.0", Evidence: tc.references}
			if len(tc.references) == 0 {
				component.Declarations = []Declaration{{Scope: ScopeDevelopment}}
			}
			for _, ref := range tc.references {
				component.Declarations = append(component.Declarations, Declaration{Scope: ScopeDevelopment, Evidence: []Reference{ref}})
			}
			native := Normalize(Document{Components: []Component{component}})
			before, err := json.Marshal(native)
			if err != nil {
				t.Fatal(err)
			}
			bound := Normalize(WithOrigin(native, origin))
			merged := Merge(Results{origin.AnalyzerID: {Origin: origin, Status: StatusComplete, Document: native}})
			got := merged.Components[0]
			if len(got.Evidence) != tc.want || !reflect.DeepEqual(got.Evidence, bound.Components[0].Evidence) {
				t.Fatalf("unexpected merged evidence: %+v", got.Evidence)
			}
			for _, ref := range got.Evidence {
				if ref.AnalyzerID != origin.AnalyzerID || ref.RunID != origin.RunID || ref.InputSnapshot != origin.InputSnapshot {
					t.Fatalf("execution attribution lost: %+v", ref)
				}
			}
			if !reflect.DeepEqual(got.Declarations, bound.Components[0].Declarations) {
				t.Fatalf("merge changed declaration identities or evidence: %+v", got.Declarations)
			}
			data, err := Marshal(merged)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Unmarshal(data); err != nil {
				t.Fatal(err)
			}
			after, err := json.Marshal(native)
			if err != nil || string(before) != string(after) {
				t.Fatal("merge mutated the independent analyzer result", err)
			}
		})
	}
}

func TestMissingDeclarationEvidenceKeepsOwnAttribution(t *testing.T) {
	origin := Origin{Kind: OriginAnalyzer, AnalyzerID: "engine", RunID: "run"}
	document := Document{Components: []Component{{Name: "one", PURL: "pkg:npm/one@1", Evidence: []Reference{{NodeID: "located", Location: &Location{Path: "lock"}}}, Declarations: []Declaration{{Version: "1"}}}}}
	bound := WithOrigin(document, origin)
	component := bound.Components[0]
	if len(component.Evidence) != 1 || component.Evidence[0].Location == nil {
		t.Fatal("native component location was replaced")
	}
	declaration := component.Declarations[0]
	if len(declaration.Evidence) != 1 || declaration.Evidence[0].Location != nil || declaration.Evidence[0].RunID != origin.RunID {
		t.Fatalf("declaration borrowed an unrelated location: %+v", declaration)
	}
	if declaration.ID != DeclarationID(component.ID, declaration) {
		t.Fatal("declaration identity was generated before fallback attribution")
	}
}
