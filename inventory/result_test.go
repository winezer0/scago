package inventory

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

// This contract reproduces the independent-module expectations in OpenSCA's
// inventory/graph_test.go and MurphySec's inspector/inventory_test.go, extending
// them with production/development shared descendants and standalone evidence.
func moduleContract(t *testing.T) Result {
	t.Helper()
	a := Component{ID: "project-a", PURL: "pkg:maven/fixture/a@1", Name: "a"}
	b := Component{ID: "project-b", PURL: "pkg:maven/fixture/b@1", Name: "b"}
	optional, line := true, 3
	evidence := []Reference{{Location: &Location{Path: "a/pom.xml", Line: &line, LineBase: 1, ColumnBase: -1}}}
	library := Component{ID: "library", PURL: "pkg:maven/fixture/library@2", Version: "2", Ecosystem: "Maven", Name: "library", Declarations: []Declaration{
		{ID: "a-library", NodeID: "library-a", Version: "1", Scope: ScopeDevelopment, Optional: &optional, Conditions: []string{"jdk>=17"}, Exclusions: []string{"fixture:excluded"}, Evidence: evidence},
		{ID: "b-library", NodeID: "library-b", Version: "[1,3)", Evidence: []Reference{{Location: &Location{Path: "b/pom.xml"}}}},
	}}
	leaf := Component{ID: "leaf", PURL: "pkg:maven/fixture/leaf@1", Version: "1", Ecosystem: "Maven", Declarations: []Declaration{
		{ID: "a-leaf", NodeID: "leaf-a", Version: "1", Scope: ScopeDevelopment}, {ID: "b-leaf", NodeID: "leaf-b", Version: "1"},
	}}
	indirect := Component{ID: "indirect", PURL: "pkg:maven/fixture/indirect@1", Version: "1", Ecosystem: "Maven", Declarations: []Declaration{{ID: "b-indirect", NodeID: "indirect-b", Version: "1"}}}
	node := func(id, component, module string, project bool) Node {
		return Node{ID: id, OriginalRef: id, ComponentID: component, Project: project, Context: map[string]string{ContextModule: module}}
	}
	document := Document{ProjectComponents: []Component{a, b}, Components: []Component{library, leaf, indirect},
		Nodes:        []Node{node("root-a", a.ID, "a/pom.xml", true), node("root-b", b.ID, "b/pom.xml", true), node("library-a", library.ID, "a/pom.xml", false), node("library-b", library.ID, "b/pom.xml", false), node("leaf-a", leaf.ID, "a/pom.xml", false), node("leaf-b", leaf.ID, "b/pom.xml", false), node("indirect-b", indirect.ID, "b/pom.xml", false)},
		Declarations: []Declaration{{ID: "optional", NodeID: "library-b", SubjectPURL: "pkg:maven/fixture/optional@1", Version: "1", Disposition: DeclarationNotPropagated, Reason: ReasonExternalOptional}},
		Decisions:    []Decision{{Kind: DecisionMediation, NodeID: "library-a", DeclarationIDs: []string{"a-library"}, Original: "1", Effective: "2", Native: json.RawMessage(`{"managed":true}`), Context: map[string]string{ContextModule: "a/pom.xml"}}, {Kind: DecisionMediation, NodeID: "library-b", DeclarationIDs: []string{"b-library"}, Original: "[1,3)", Effective: "2"}},
	}
	for _, endpoints := range [][3]string{{"root-a", "library-a", "a-library"}, {"root-b", "library-b", "b-library"}, {"library-a", "leaf-a", "a-leaf"}, {"library-b", "leaf-b", "b-leaf"}, {"leaf-b", "indirect-b", "b-indirect"}} {
		relation := Dependency(endpoints[0], endpoints[1])
		relation.DeclarationIDs = []string{endpoints[2]}
		document.Relations = append(document.Relations, relation)
	}
	result, err := (Result{Status: StatusComplete, Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: "fixture", RunID: "run"}, Document: document}).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestResultStatusAndConsistency(t *testing.T) {
	for _, test := range []struct {
		name           string
		status, impact string
		want           string
	}{
		{"complete", StatusComplete, CoverageNone, StatusComplete}, {"unknown coverage", "", CoverageNone, StatusPartial}, {"coverage gap", StatusComplete, CoverageIncomplete, StatusPartial}, {"conservative partial", StatusPartial, CoverageNone, StatusPartial}, {"failed", StatusFailed, CoverageIncomplete, StatusFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := Result{Status: test.status, Diagnostics: []Diagnostic{{Code: "test", CoverageImpact: test.impact}}}
			got, err := input.Normalize()
			if err != nil || got.Status != test.want {
				t.Fatalf("result=%+v error=%v", got, err)
			}
			if err := got.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, test := range []struct {
		name   string
		change func(*Result)
		want   error
	}{
		{"outer schema", func(r *Result) { r.SchemaVersion = "99" }, ErrSchema},
		{"inner schema", func(r *Result) { r.Document.SchemaVersion = "99" }, ErrSchema},
		{"origin mismatch", func(r *Result) { r.Document.Origin.RunID = "other" }, ErrInvalidResult},
		{"unknown status", func(r *Result) { r.Status = "success" }, ErrInvalidResult},
		{"failed facts", func(r *Result) { r.Status = StatusFailed }, ErrInvalidResult},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := moduleContract(t)
			test.change(&result)
			if _, err := result.Normalize(); !errors.Is(err, test.want) {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestResultJSONRejectsContradictoryCoverageAndOwnsReadback(t *testing.T) {
	result := moduleContract(t)
	issue := Diagnostic{Code: "missing-pom", CoverageImpact: CoverageIncomplete, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{{NodeRef: "library-b", ComponentRef: "library", DeclarationRef: "b-library", Module: "b/pom.xml"}}}
	result.Document.Diagnostics, result.Diagnostics = []Diagnostic{issue}, []Diagnostic{issue}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var back Result
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.Status != StatusPartial || len(back.AllDiagnostics()) != 1 || len(back.Diagnostics) != 0 {
		t.Fatalf("duplicate or false completeness: %+v", back)
	}
	encoded, err := json.Marshal(back)
	if err != nil || !bytes.Equal(data, encoded) {
		t.Fatalf("unstable readback: %v", err)
	}
	invalid := bytes.Replace(data, []byte(`"status":"partial"`), []byte(`"status":"complete"`), 1)
	before := back
	if err := json.Unmarshal(invalid, &back); !errors.Is(err, ErrInvalidResult) {
		t.Fatalf("accepted false completeness: %v", err)
	}
	if !reflect.DeepEqual(before, back) {
		t.Fatal("failed decode changed prior published result")
	}
}

func TestDeclarationResolutionIncludesProjectAndStandaloneEvidence(t *testing.T) {
	result := moduleContract(t)
	// A consumed reactor package also exists as a source module. Normalization
	// moves its facts to ProjectComponents without changing the consumed role.
	result.Document.ProjectComponents = append(result.Document.ProjectComponents, Component{ID: "library", PURL: "pkg:maven/fixture/library@2"})
	result.Document.Nodes = append(result.Document.Nodes, Node{ID: "source-library", OriginalRef: "source-library", ComponentID: "library", Project: true})
	result.Document.Decisions = append(result.Document.Decisions, Decision{Kind: DecisionExclusion, NodeID: "library-b", DeclarationIDs: []string{"optional"}, Original: "1"})
	result, err := result.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	resolutions := DeclarationResolutions(result.Document)
	if len(resolutions) != 3 || resolutions["a-library"].Version != "2" || resolutions["b-library"].Conflict || !resolutions["optional"].Excluded {
		t.Fatalf("resolutions=%+v", resolutions)
	}
	for _, analyzer := range []string{"murphy", "opensca"} {
		doc := WithOrigin(result.Document, Origin{Kind: OriginAnalyzer, AnalyzerID: analyzer})
		data, err := Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		read, err := Unmarshal(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(DeclarationResolutions(read)) != 3 {
			t.Fatal("lost project/standalone decisions after origin binding and readback")
		}
	}
}

func TestGraphOwnershipRejectsExistingButWrongReferences(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Document)
	}{
		{"empty node", func(d *Document) { d.Nodes[0].ID = "" }},
		{"duplicate component", func(d *Document) { d.Components[1].ID = d.Components[0].ID }},
		{"duplicate relation", func(d *Document) { d.Relations[1].ID = d.Relations[0].ID }},
		{"duplicate decision", func(d *Document) { d.Decisions[1].ID = d.Decisions[0].ID }},
		{"duplicate declaration", func(d *Document) { d.Components[0].Declarations[1].ID = d.Components[0].Declarations[0].ID }},
		{"declaration component", func(d *Document) { d.Components[0].Declarations[0].NodeID = "leaf-a" }},
		{"relation declaration", func(d *Document) { d.Relations[0].DeclarationIDs = []string{"b-library"} }},
		{"standalone effective edge", func(d *Document) { d.Relations[1].DeclarationIDs = []string{"optional"} }},
		{"decision declaration", func(d *Document) { d.Decisions[0].NodeID = "library-b" }},
		{"diagnostic component", func(d *Document) {
			d.Diagnostics = []Diagnostic{{Code: "test", Occurrences: []DiagnosticOccurrence{{NodeRef: "library-a", ComponentRef: "leaf"}}}}
		}},
		{"diagnostic module", func(d *Document) {
			d.Diagnostics = []Diagnostic{{Code: "test", Occurrences: []DiagnosticOccurrence{{NodeRef: "library-a", Module: "b/pom.xml"}}}}
		}},
		{"diagnostic declaration", func(d *Document) {
			d.Diagnostics = []Diagnostic{{Code: "test", Occurrences: []DiagnosticOccurrence{{NodeRef: "library-a", DeclarationRef: "b-library"}}}}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := moduleContract(t)
			test.change(&result.Document)
			if err := ValidateReferences(result.Document); err == nil {
				t.Fatal("accepted inconsistent ownership")
			}
		})
	}
}

func TestIndependentModuleVersionsAndEnvelopeDiagnosticsSurviveMerge(t *testing.T) {
	result := moduleContract(t)
	right := ownComponents([]Component{result.Document.Components[0]})[0]
	right.ID, right.PURL, right.Version = "library-three", "pkg:maven/fixture/library@3", "3"
	right.Declarations = right.Declarations[1:]
	result.Document.Components[0].Declarations = result.Document.Components[0].Declarations[:1]
	result.Document.Components = append(result.Document.Components, right)
	for i := range result.Document.Nodes {
		if result.Document.Nodes[i].ID == "library-b" {
			result.Document.Nodes[i].ComponentID = right.ID
		}
	}
	for i := range result.Document.Decisions {
		if result.Document.Decisions[i].NodeID == "library-b" {
			result.Document.Decisions[i].Effective = "3"
		}
	}
	issue := Diagnostic{Code: "missing", Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{{NodeRef: "library-b", ComponentRef: right.ID, DeclarationRef: "b-library", Module: "b/pom.xml"}}}
	result.Diagnostics, result.Document.Diagnostics = []Diagnostic{issue}, []Diagnostic{issue}
	results := Results{}
	for _, name := range []string{"murphy", "opensca"} {
		copy := result
		copy.Origin = Origin{Kind: OriginAnalyzer, AnalyzerID: name}
		copy.Document = WithOrigin(copy.Document, copy.Origin)
		copy.Diagnostics = nil
		results[name] = copy
	}
	merged := Merge(results)
	if err := ValidateReferences(merged); err != nil {
		t.Fatal(err)
	}
	if len(merged.Components) != 4 || len(merged.Nodes) != 14 || len(merged.Diagnostics) != 2 {
		t.Fatalf("cross-module/source collapse: %+v", merged)
	}
	resolutions := DeclarationResolutions(merged)
	versions := map[string]int{}
	for _, resolution := range resolutions {
		if resolution.Conflict {
			t.Fatal("wrong-module decision")
		}
		versions[resolution.Version]++
	}
	if versions["2"] != 2 || versions["3"] != 2 {
		t.Fatalf("module winners=%v", versions)
	}
	// An outer diagnostic must be rebound together with document IDs, not
	// appended with stale references after WithOrigin.
	result.Document.Diagnostics = nil
	bound := Merge(Results{"fixture": result})
	if err := ValidateReferences(bound); err != nil {
		t.Fatal("outer diagnostic was not rebound:", err)
	}
	data, err := Marshal(bound)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Unmarshal(data); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizePreservesOccurrencesAndDoesNotGuessSharedEdgeDeclarations(t *testing.T) {
	root := Component{PURL: "pkg:maven/fixture/root@1", BOMRef: "module-a"}
	other := root
	other.BOMRef = "module-b"
	document := Normalize(Document{ProjectComponents: []Component{root, other}})
	if len(document.ProjectComponents) != 1 || len(document.Nodes) != 2 {
		t.Fatal("source module occurrences collapsed")
	}
	if err := ValidateReferences(document); err != nil {
		t.Fatal(err)
	}
	result := moduleContract(t)
	for i := range result.Document.Relations {
		if result.Document.Relations[i].To == "library-a" || result.Document.Relations[i].To == "library-b" {
			result.Document.Relations[i].To = "library-a"
			result.Document.Relations[i].DeclarationIDs = nil
		}
	}
	document = Normalize(result.Document)
	for _, relation := range document.Relations {
		if relation.To == "library-a" && len(relation.DeclarationIDs) > 0 {
			t.Fatal("guessed a declaration's incoming parent")
		}
	}
}
