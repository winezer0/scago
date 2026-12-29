package inventory

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestResultScopeKeepsModulePathsAndProductionDescendants(t *testing.T) {
	for _, test := range []struct {
		name                                    string
		scope                                   Scope
		components, nodes, relations, decisions int
	}{
		{"all", Scope{}, 3, 7, 5, 2}, {"production", Scope{ExcludeDev: true}, 3, 5, 3, 1},
		{"direct", Scope{DirectOnly: true}, 1, 4, 2, 2}, {"direct production", Scope{ExcludeDev: true, DirectOnly: true}, 1, 3, 1, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := moduleContract(t)
			before, err := json.Marshal(original)
			if err != nil {
				t.Fatal(err)
			}
			got, err := original.ForScope(test.scope)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Document.Components) != test.components || len(got.Document.Nodes) != test.nodes || len(got.Document.Relations) != test.relations || len(got.Document.Decisions) != test.decisions {
				t.Fatalf("wrong projection: %+v", got.Document)
			}
			if len(got.Document.ProjectComponents) != 2 || got.Document.Components[0].Scope == ScopeDevelopment {
				t.Fatal("shared production facts lost")
			}
			if got.Status != StatusComplete {
				t.Fatalf("status=%s", got.Status)
			}
			if test.scope != (Scope{}) && (got.Scope == nil || *got.Scope != test.scope) {
				t.Fatal("projected result does not identify its analysis scope")
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var read Result
			if err := json.Unmarshal(data, &read); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(PackageEdges(read.Document), PackageEdges(got.Document)) {
				t.Fatal("projected graph changed on persistence")
			}
			if !reflect.DeepEqual(read.Scope, got.Scope) {
				t.Fatal("scope lost during persistence")
			}
			after, err := json.Marshal(original)
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Fatal("projection changed original")
			}
		})
	}
}

func TestResultScopeCoverageAndExecutionFailures(t *testing.T) {
	dev := DiagnosticOccurrence{NodeRef: "library-a", ComponentRef: "library", DeclarationRef: "a-library", Module: "a/pom.xml", Scope: ScopeDevelopment}
	prod := DiagnosticOccurrence{NodeRef: "library-b", ComponentRef: "library", DeclarationRef: "b-library", Module: "b/pom.xml"}
	for _, test := range []struct {
		name   string
		issue  Diagnostic
		count  int
		status string
	}{
		{"development only", Diagnostic{Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{dev}}, 0, StatusComplete},
		{"shared production", Diagnostic{Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{dev, prod}, OccurrenceCount: 7}, 1, StatusPartial},
		{"unknown attribution", Diagnostic{Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete, Occurrences: []DiagnosticOccurrence{dev}}, 1, StatusPartial},
		{"task execution", Diagnostic{Category: DiagnosticExecution, CoverageImpact: CoverageIncomplete}, 1, StatusPartial},
		{"owned execution", Diagnostic{Category: DiagnosticExecution, CoverageImpact: CoverageIncomplete, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{dev}}, 1, StatusPartial},
		{"informational", Diagnostic{Category: DiagnosticPolicy, CoverageImpact: CoverageNone}, 1, StatusComplete},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := moduleContract(t)
			test.issue.Code = test.name
			result.Document.Diagnostics = []Diagnostic{test.issue}
			got, err := result.ForScope(Scope{ExcludeDev: true})
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != test.status || len(got.AllDiagnostics()) != test.count {
				t.Fatalf("result=%+v", got)
			}
			if test.name == "shared production" {
				issue := got.Document.Diagnostics[0]
				if len(issue.Occurrences) != 1 || issue.Occurrences[0].NodeRef != "library-b" || issue.OccurrenceCount != 0 {
					t.Fatalf("incorrect projected attribution/count: %+v", issue)
				}
			}
			if test.name == "unknown attribution" || test.name == "owned execution" {
				if got.Document.Diagnostics[0].AttributionComplete || got.Document.Diagnostics[0].Occurrences[0].NodeRef != "" {
					t.Fatal("removed link still appears authoritative")
				}
			}
			if test.issue.Category == DiagnosticExecution && !test.issue.IncompleteForScope(true) {
				t.Fatal("scope evaluation concealed an execution failure")
			}
		})
	}
	result := moduleContract(t)
	result.Status = StatusPartial
	got, err := result.ForScope(Scope{ExcludeDev: true})
	if err != nil || got.Status != StatusPartial {
		t.Fatal("unexplained partial was promoted", err)
	}
}

func TestProjectionOwnsNestedEvidenceAndMaps(t *testing.T) {
	original := moduleContract(t)
	got, err := original.ForScope(Scope{})
	if err != nil {
		t.Fatal(err)
	}
	got.Document.Nodes[0].Context[ContextModule] = "changed"
	declaration := &got.Document.Components[0].Declarations[0]
	declaration.Conditions[0] = "changed"
	declaration.Exclusions[0] = "changed"
	*declaration.Optional = false
	*declaration.Evidence[0].Location.Line = 99
	got.Document.Decisions[0].Native = append(got.Document.Decisions[0].Native[:0], []byte(`{}`)...)
	if original.Document.Nodes[0].Context[ContextModule] != "a/pom.xml" || original.Document.Components[0].Declarations[0].Conditions[0] != "jdk>=17" || !*original.Document.Components[0].Declarations[0].Optional || *original.Document.Components[0].Declarations[0].Evidence[0].Location.Line != 3 {
		t.Fatal("projection aliases original evidence")
	}
}

func TestMatchingProjectionRetainsValidReferences(t *testing.T) {
	result := moduleContract(t)
	result.Document.Components[2].IdentityStatus = IdentityIncomplete
	result.Document.Diagnostics = []Diagnostic{{Code: "missing", CoverageImpact: CoverageIncomplete, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{{NodeRef: "indirect-b", ComponentRef: "indirect", DeclarationRef: "b-indirect"}}}}
	got := ForMatching(result.Document)
	if err := ValidateReferences(got); err != nil {
		t.Fatal(err)
	}
	if len(got.Components) != 2 || len(got.Nodes) != 6 || len(got.Relations) != 4 || got.Diagnostics[0].AttributionComplete {
		t.Fatalf("incomplete graph pruning: %+v", got)
	}
	if result.Document.Diagnostics[0].Occurrences[0].NodeRef != "indirect-b" {
		t.Fatal("matching changed original diagnostic")
	}
}

func TestScopePreservesUninstantiatedEvidenceAndDropsDependentPaths(t *testing.T) {
	result := moduleContract(t)
	// A known package without an occurrence has unknown reachability. A child
	// with a verified path exclusively below development must disappear.
	result.Document.Components = append(result.Document.Components, Component{ID: "unlocated", PURL: "pkg:maven/fixture/unlocated@1", Version: "1"})
	result.Document.Diagnostics = []Diagnostic{{Code: "unlocated-metadata", CoverageImpact: CoverageIncomplete, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{{ComponentRef: "unlocated"}}}}
	for i := range result.Document.Components[1].Declarations {
		result.Document.Components[1].Declarations[i].Scope = ""
	}
	for i := range result.Document.Relations {
		if result.Document.Relations[i].From == "library-b" {
			result.Document.Relations[i].To = "indirect-b"
			result.Document.Relations[i].DeclarationIDs = []string{"b-indirect"}
			result.Document.Relations[i].ID = "other-parent"
		}
	}
	got, err := result.ForScope(Scope{ExcludeDev: true})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, component := range got.Document.Components {
		seen[component.ID] = true
	}
	if !seen["unlocated"] || !seen["leaf"] {
		t.Fatal("unknown or independently observed evidence lost")
	}
	if got.Status != StatusPartial || len(got.Document.Diagnostics) != 1 {
		t.Fatal("uninstantiated dependency's coverage gap disappeared")
	}
	for _, node := range got.Document.Nodes {
		if node.ID == "leaf-a" {
			t.Fatal("descendant survives only through a removed development path")
		}
	}
}

func TestScopeProjectionCannotRestorePreviouslyRemovedFacts(t *testing.T) {
	result, err := moduleContract(t).ForScope(Scope{ExcludeDev: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := result.ForScope(Scope{DirectOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.Scope == nil || !got.Scope.ExcludeDev || !got.Scope.DirectOnly || len(got.Document.Nodes) != 3 {
		t.Fatal("projection scope was widened", got.Scope)
	}
	got.Scope.ExcludeDev = false
	if !result.Scope.ExcludeDev {
		t.Fatal("scope pointer aliases original result")
	}
}
