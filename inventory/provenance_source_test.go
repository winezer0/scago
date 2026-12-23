package inventory

import (
	"encoding/json"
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
