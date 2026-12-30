package inventory

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestMatchingRetainsConsumedProjectIdentity(t *testing.T) {
	result := moduleContract(t)
	result.Document.ProjectComponents = append(result.Document.ProjectComponents, Component{ID: "library", PURL: "pkg:maven/fixture/library@2", Name: "library", Version: "2", Ecosystem: "Maven"})
	result.Document.Nodes = append(result.Document.Nodes, Node{ID: "source-library", ComponentID: "library", Project: true, Context: map[string]string{ContextModule: "source/pom.xml"}})
	result.Document.Diagnostics = append(result.Document.Diagnostics, Diagnostic{Code: "source-note", CoverageImpact: CoverageNone, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{{NodeRef: "source-library", ComponentRef: "library"}, {NodeRef: "library-b", ComponentRef: "library"}}})
	result, err := result.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		scope Scope
		want  int
	}{
		{"all", Scope{}, 3}, {"production", Scope{ExcludeDev: true}, 3}, {"direct", Scope{DirectOnly: true}, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			view, err := result.ForScope(test.scope)
			if err != nil {
				t.Fatal(err)
			}
			got := ForMatching(view.Document)
			if len(got.Components) != test.want {
				t.Fatalf("candidates=%+v", got.Components)
			}
			found := false
			for _, c := range got.Components {
				if c.ID == "library" {
					found = c.Version == "2" && c.PURL == "pkg:maven/fixture/library@2"
				}
			}
			if !found {
				t.Fatal("consumed project identity lost")
			}
			if err := ValidateReferences(got); err != nil {
				t.Fatal(err)
			}
			if next := ForMatching(got); !reflect.DeepEqual(got, next) {
				t.Fatal("matching is not idempotent")
			}
			data, err := Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			back, err := Unmarshal(data)
			if err != nil {
				t.Fatal(err)
			}
			if len(ForMatching(back).Components) != test.want {
				t.Fatal("readback lost candidate")
			}
			for _, n := range got.Nodes {
				if !n.Project && n.ComponentID == "library" && n.ID != "library-a" && n.ID != "library-b" {
					t.Fatal("occurrence identity changed")
				}
			}
		})
	}
	after, err := json.Marshal(result)
	if err != nil || string(before) != string(after) {
		t.Fatal("matching mutated full result")
	}
}

func TestMatchingDoesNotReviveFilteredConsumption(t *testing.T) {
	for _, test := range []struct {
		name                string
		consume, excludeDev bool
		want                int
	}{
		{"pure project", false, false, 0},
		{"consumed module", true, false, 1},
		{"consumption excluded", true, true, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			component := Component{PURL: "pkg:maven/fixture/common@1", Version: "1", Name: "common", Ecosystem: "Maven"}
			component.ID = ComponentID(component, Origin{})
			document := Document{ProjectComponents: []Component{component}, Nodes: []Node{{ID: "source", Project: true, ComponentID: component.ID}}}
			if test.consume {
				document.Nodes = append(document.Nodes, Node{ID: "consumer", ComponentID: component.ID, Directness: DirectnessDirect})
				document.ProjectComponents[0].Declarations = []Declaration{{ID: "decl", NodeID: "consumer", Version: "1", Scope: ScopeDevelopment}}
				document.Relations = []Relation{Dependency("source", "consumer")}
			}
			result, err := (Result{Status: StatusComplete, Document: document}).Normalize()
			if err != nil {
				t.Fatal(err)
			}
			view, err := result.ForScope(Scope{ExcludeDev: test.excludeDev})
			if err != nil {
				t.Fatal(err)
			}
			got := ForMatching(view.Document)
			if len(got.Components) != test.want {
				t.Fatalf("candidates=%+v", got.Components)
			}
			if err := ValidateReferences(got); err != nil {
				t.Fatal(err)
			}
			if test.want == 0 && len(got.Nodes) != 1 {
				t.Fatal("filtered occurrence survived")
			}
		})
	}
}

func TestMatchingMultipleRootVersionsKeepSeparateConsumption(t *testing.T) {
	document := Document{}
	for _, version := range []string{"1", "2"} {
		c := Component{PURL: "pkg:maven/fixture/common@" + version, Version: version, Name: "common", Ecosystem: "Maven", BOMRef: "source-" + version}
		c.ID = ComponentID(c, Origin{})
		document.ProjectComponents = append(document.ProjectComponents, c)
		context := map[string]string{ContextModule: "module-" + version}
		document.Nodes = append(document.Nodes, Node{ID: "root-" + version, ComponentID: c.ID, Project: true, Context: context}, Node{ID: "consumer-" + version, ComponentID: c.ID, Context: context, Directness: DirectnessDirect})
		document.Relations = append(document.Relations, Dependency("root-"+version, "consumer-"+version))
	}
	result, err := (Result{Status: StatusComplete, Document: document}).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	got := ForMatching(result.Document)
	if len(got.Components) != 2 || len(got.Nodes) != 4 || len(got.Relations) != 2 {
		t.Fatalf("lost conditional versions or paths: %+v", got)
	}
	if err := ValidateReferences(got); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Unmarshal(data)
	if err != nil || len(ForMatching(back).Components) != 2 {
		t.Fatal("lost versions after persistence", err)
	}
}
