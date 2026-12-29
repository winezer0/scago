package inventory

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func analysisContract() *Analysis {
	return &Analysis{Mode: AnalysisWorkspace, Root: ".", DiscoveryComplete: true,
		Inputs:   []AnalysisInput{{Path: "pom.xml", Role: InputEntry, Reason: "independent_entry"}, {Path: "child/pom.xml", Role: InputModule, Reason: "selected_module", Owners: []string{"pom.xml"}, Selections: []InputSelection{{Entry: "pom.xml", State: SelectionActive, Reason: "selected_in_every_target_scenario", Conditions: []string{"jdk=17"}}}}},
		Projects: []ProjectAnalysis{{Entry: "pom.xml", Status: StatusComplete, SelectionComplete: true, Modules: []string{"pom.xml", "child/pom.xml"}, DiagnosticCodes: []string{"observed"}}}}
}

func TestAnalysisRoundtripOwnershipAndCompleteness(t *testing.T) {
	result, err := (Result{Document: Document{Analysis: analysisContract()}}).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var back Result
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Document.Analysis, result.Document.Analysis) {
		t.Fatal("analysis boundary lost on readback")
	}
	clone := Normalize(result.Document)
	clone.Analysis.Inputs[1].Owners[0] = "changed"
	clone.Analysis.Projects[0].Modules[0] = "changed"
	clone.Analysis.Projects[0].DiagnosticCodes[0] = "changed"
	clone.Analysis.Inputs[1].Selections[0].Conditions[0] = "changed"
	clone.Analysis.Inputs[1].Selections[0].Reason = "changed"
	if !reflect.DeepEqual(result.Document.Analysis, analysisContract()) {
		t.Fatal("normalization aliased boundary slices")
	}
	result.Document.Analysis.DiscoveryComplete = false
	partial, err := result.Normalize()
	if err != nil || partial.Status != StatusPartial {
		t.Fatalf("partial=%+v err=%v", partial, err)
	}
	encoded, err := json.Marshal(partial)
	if err != nil {
		t.Fatal(err)
	}
	contradiction := bytes.Replace(encoded, []byte(`"status":"partial"`), []byte(`"status":"complete"`), 1)
	if err := json.Unmarshal(contradiction, &back); err == nil {
		t.Fatal("accepted complete with unfinished discovery")
	}
	for _, scope := range []Scope{{ExcludeDev: true}, {DirectOnly: true}} {
		projected, err := partial.ForScope(scope)
		if err != nil || projected.Status != StatusPartial {
			t.Fatalf("scope erased discovery failure: %+v %v", projected, err)
		}
	}
}

func TestAnalysisRejectsInvalidStoredBoundaries(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Analysis)
	}{
		{"mode", func(a *Analysis) { a.Mode = "unknown" }},
		{"root", func(a *Analysis) { a.Root = "../outside" }},
		{"path", func(a *Analysis) { a.Inputs[0].Path = "../pom.xml" }},
		{"duplicate input", func(a *Analysis) { a.Inputs = append(a.Inputs, a.Inputs[0]) }},
		{"reason", func(a *Analysis) { a.Inputs[0].Reason = "" }},
		{"role", func(a *Analysis) { a.Inputs[0].Role = "unknown" }},
		{"owner", func(a *Analysis) { a.Inputs[1].Owners = []string{"missing.xml"} }},
		{"entry", func(a *Analysis) { a.Projects[0].Entry = "child/pom.xml" }},
		{"duplicate project", func(a *Analysis) { a.Projects = append(a.Projects, a.Projects[0]) }},
		{"status", func(a *Analysis) { a.Projects[0].Status = "unknown" }},
		{"module", func(a *Analysis) { a.Projects[0].Modules = []string{"missing.xml"} }},
		{"duplicate module", func(a *Analysis) { a.Projects[0].Modules = append(a.Projects[0].Modules, "pom.xml") }},
		{"unselected module", func(a *Analysis) { a.Inputs[1].Role = InputUnselected }},
		{"missing project", func(a *Analysis) { a.Projects = nil }},
		{"selection entry", func(a *Analysis) { a.Inputs[1].Selections[0].Entry = "missing.xml" }},
		{"duplicate selection", func(a *Analysis) { a.Inputs[1].Selections = append(a.Inputs[1].Selections, a.Inputs[1].Selections[0]) }},
		{"selection state", func(a *Analysis) { a.Inputs[1].Selections[0].State = "unknown" }},
		{"selection reason", func(a *Analysis) { a.Inputs[1].Selections[0].Reason = "" }},
		{"missing witness", func(a *Analysis) { a.Inputs[1].Selections[0].Conditions = nil }},
		{"empty witness", func(a *Analysis) { a.Inputs[1].Selections[0].Conditions = []string{""} }},
		{"unexplored witness", func(a *Analysis) { a.Inputs[1].Selections[0].State = SelectionUnexplored }},
		{"inactive without proof", func(a *Analysis) {
			a.Projects[0].SelectionComplete = false
			a.Inputs[1].Selections[0].State = SelectionInactive
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := analysisContract()
			test.change(a)
			data, err := json.Marshal(Normalize(Document{Analysis: a}))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Unmarshal(data); err == nil {
				t.Fatal("accepted invalid stored boundary")
			}
			if _, err := (Result{Document: Document{Analysis: a}}).Normalize(); err == nil {
				t.Fatal("accepted invalid result boundary")
			}
		})
	}
}

func TestUnexploredInputCannotBeStoredAsCompleteOrHiddenByScope(t *testing.T) {
	a := analysisContract()
	a.Projects[0].SelectionComplete = false
	a.Inputs[1].Selections[0] = InputSelection{Entry: "pom.xml", State: SelectionUnexplored, Reason: "selection_not_fully_explored"}
	result, err := (Result{Document: Document{Analysis: a}}).Normalize()
	if err != nil || result.Status != StatusPartial {
		t.Fatalf("unexplored selection implied complete: %+v %v", result, err)
	}
	projected, err := result.ForScope(Scope{ExcludeDev: true, DirectOnly: true})
	if err != nil || projected.Status != StatusPartial {
		t.Fatalf("scope hid unexplored input: %+v %v", projected, err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte(`"status":"partial"`), []byte(`"status":"complete"`), 1)
	var back Result
	if err := json.Unmarshal(data, &back); err == nil {
		t.Fatal("stored complete status accepted for unexplored selection")
	}
}

func TestAnalysisScopeKeepsOriginalProjectStatuses(t *testing.T) {
	for _, status := range []string{StatusPartial, StatusFailed} {
		t.Run(status, func(t *testing.T) {
			a := analysisContract()
			a.Projects[0].Status = status
			result, err := (Result{Document: Document{Analysis: a}}).Normalize()
			if err != nil {
				t.Fatal(err)
			}
			projected, err := result.ForScope(Scope{ExcludeDev: true})
			if err != nil || projected.Status != StatusPartial || projected.Document.Analysis.Projects[0].Status != status {
				t.Fatalf("projected=%+v err=%v", projected, err)
			}
		})
	}
}
