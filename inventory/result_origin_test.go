package inventory

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestResultOriginRebindsBothDiagnosticLayers(t *testing.T) {
	input := moduleContract(t)
	input.Status = StatusPartial
	input.Diagnostics = []Diagnostic{{Code: "task-gap", Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete,
		ComponentRef: "library", AttributionComplete: true, Occurrences: []DiagnosticOccurrence{{ComponentRef: "library", NodeRef: "library-a", DeclarationRef: "a-library"}}}}
	before, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, engine := range []string{"embedded", "cli"} {
		t.Run(engine, func(t *testing.T) {
			origin := Origin{Kind: OriginAnalyzer, AnalyzerID: engine, RunID: "task/1/" + engine, InputSnapshot: "snapshot"}
			got, err := input.WithOrigin(origin)
			if err != nil {
				t.Fatal(err)
			}
			if got.Origin != origin || got.Document.Origin != origin || got.Status != StatusPartial || len(got.Diagnostics) != 1 {
				t.Fatalf("lost envelope: %+v", got)
			}
			issue := got.Diagnostics[0]
			if issue.Occurrences[0].NodeRef == "library-a" || issue.Occurrences[0].DeclarationRef == "a-library" {
				t.Fatal("task diagnostic retained stale references")
			}
			if err := got.Validate(); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var read Result
			if err := json.Unmarshal(data, &read); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(read, got) {
				t.Fatal("rebound result changed on readback")
			}
			view, err := read.ForScope(Scope{ExcludeDev: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(view.Diagnostics) != 0 || view.Status != StatusComplete {
				t.Fatalf("task diagnostic no longer follows its occurrence: %+v", view)
			}
		})
	}
	after, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("host binding mutated producer result")
	}
}

func TestResultOriginRejectsInvalidInputAndPreservesScope(t *testing.T) {
	input := moduleContract(t)
	input.Document.Nodes[0].ComponentID = "missing"
	if _, err := input.WithOrigin(Origin{AnalyzerID: "host"}); err == nil {
		t.Fatal("invalid input accepted")
	}
	view, err := moduleContract(t).ForScope(Scope{DirectOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := view.WithOrigin(Origin{Kind: OriginAnalyzer, AnalyzerID: "host"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Scope, view.Scope) || got.Status != view.Status {
		t.Fatal("rebinding changed coverage or scope")
	}
}
