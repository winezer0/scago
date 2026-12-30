package inventory

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestDirectOnlyRetainsUnknownAfterPersistence(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(map[bool]string{false: "unknown", true: "known direct"}[direct], func(t *testing.T) {
			result, err := (Result{Status: StatusComplete, Document: Document{Components: []Component{{PURL: "pkg:maven/g/library@1", Direct: direct}}}}).Normalize()
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var restored Result
			if err := json.Unmarshal(data, &restored); err != nil {
				t.Fatal(err)
			}
			view, err := restored.ForScope(Scope{DirectOnly: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(view.Document.Components) != 1 {
				t.Fatal("uncertain dependency disappeared")
			}
			if direct && view.Status != StatusComplete || !direct && view.Status != StatusPartial {
				t.Fatalf("dishonest coverage: %s", view.Status)
			}
			if !direct && (len(view.AllDiagnostics()) != 1 || view.AllDiagnostics()[0].Code != DiagnosticDirectnessUnknown) {
				t.Fatal("missing directness diagnostic")
			}
			again, err := view.ForScope(Scope{DirectOnly: true})
			if err != nil || len(again.AllDiagnostics()) != len(view.AllDiagnostics()) {
				t.Fatal("projection is not idempotent")
			}
			if restored.Status != StatusComplete || len(restored.AllDiagnostics()) != 0 {
				t.Fatal("projection changed full result")
			}
		})
	}
}

func TestRelationsCannotCrossResolutionGraphs(t *testing.T) {
	for _, key := range []string{ContextEntry, ContextModule, ContextScenario} {
		t.Run(key, func(t *testing.T) {
			component := Component{ID: "library", PURL: "pkg:maven/g/library@1"}
			left := Occurrence(component, Origin{}, "left", map[string]string{key: "left"})
			right := Occurrence(component, Origin{}, "right", map[string]string{key: "right"})
			document := Normalize(Document{Components: []Component{component}, Nodes: []Node{left, right}, Relations: []Relation{Dependency(left.ID, right.ID)}})
			if len(document.Graphs) != 2 {
				t.Fatal("independent graphs were collapsed")
			}
			if err := ValidateReferences(document); err == nil || !strings.Contains(err.Error(), "crosses graph boundary") {
				t.Fatalf("cross-graph link accepted: %v", err)
			}
			if _, err := Marshal(document); err == nil {
				t.Fatal("invalid graph was published")
			}
		})
	}
}

func TestGraphOwnershipIsValidatedAtReadAndBinding(t *testing.T) {
	document := Normalize(Document{Components: []Component{{PURL: "pkg:maven/g/library@1"}}})
	for _, test := range []string{"missing graph", "metadata mismatch", "invalid directness", "missing directness"} {
		t.Run(test, func(t *testing.T) {
			bad := ownDocument(document)
			switch test {
			case "missing graph":
				bad.Nodes[0].GraphID = "absent"
			case "metadata mismatch":
				bad.Nodes[0].Context = map[string]string{ContextModule: "foreign/pom.xml"}
			case "invalid directness":
				bad.Nodes[0].Directness = "false"
			case "missing directness":
				bad.Nodes[0].Directness = ""
			}
			data, err := json.Marshal(bad)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Unmarshal(data); err == nil {
				t.Fatal("malformed current-schema graph was repaired on read")
			}
		})
	}
	origin := Origin{Kind: OriginAnalyzer, AnalyzerID: "host", RunID: "run"}
	bound := WithOrigin(document, origin)
	if bound.Graphs[0].ID == document.Graphs[0].ID || bound.Graphs[0].Origin != origin || bound.Nodes[0].GraphID != bound.Graphs[0].ID {
		t.Fatal("graph binding was lost")
	}
	if err := ValidateReferences(bound); err != nil {
		t.Fatal(err)
	}
	merged := Merge(Results{"a": {Origin: origin, Document: document}, "b": {Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: "other"}, Document: document}})
	if len(merged.Graphs) != 2 || len(merged.Components) != 1 {
		t.Fatal("merge lost native graph ownership")
	}
	if err := ValidateReferences(merged); err != nil {
		t.Fatal(err)
	}
}

func TestSchema16RejectsOldDocumentsAndResults(t *testing.T) {
	result, err := (Result{Document: Document{Components: []Component{{PURL: "pkg:maven/g/library@1"}}}}).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if result.SchemaVersion != "1.6" || result.Document.SchemaVersion != "1.6" {
		t.Fatal("unexpected wire schema")
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, schema := range []string{"1.0", "1.1", "1.2", "1.3", "1.4", "1.5"} {
		t.Run(schema, func(t *testing.T) {
			changed := bytes.ReplaceAll(data, []byte(`"schema_version":"`+SchemaVersion+`"`), []byte(`"schema_version":"`+schema+`"`))
			var restored Result
			if err := json.Unmarshal(changed, &restored); !errors.Is(err, ErrSchema) {
				t.Fatalf("old envelope accepted: %v", err)
			}
			document := result.Document
			document.SchemaVersion = schema
			if _, err := Marshal(document); !errors.Is(err, ErrSchema) {
				t.Fatalf("old document republished: %v", err)
			}
			raw, err := json.Marshal(document)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Unmarshal(raw); !errors.Is(err, ErrSchema) {
				t.Fatalf("old document accepted: %v", err)
			}
			old := result
			old.Document = document
			if _, err := json.Marshal(old); !errors.Is(err, ErrSchema) {
				t.Fatalf("old result republished: %v", err)
			}
			if _, err := old.ForScope(Scope{DirectOnly: true}); !errors.Is(err, ErrSchema) {
				t.Fatalf("old result projected as current: %v", err)
			}
		})
	}
}

func TestSchema16RejectsMixedEnvelopeWithoutChangingReceiver(t *testing.T) {
	result := moduleContract(t)
	before, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, outer, inner string }{
		{"old envelope", "1.5", "1.6"},
		{"old document", "1.6", "1.5"},
		{"both old", "1.5", "1.5"},
	} {
		t.Run(test.name, func(t *testing.T) {
			doc := result.Document
			doc.SchemaVersion = test.inner
			wire := struct {
				SchemaVersion string   `json:"schema_version"`
				Origin        Origin   `json:"origin"`
				Status        string   `json:"status"`
				Document      Document `json:"document"`
			}{test.outer, result.Origin, result.Status, doc}
			data, err := json.Marshal(wire)
			if err != nil {
				t.Fatal(err)
			}
			restored := result
			if err := json.Unmarshal(data, &restored); !errors.Is(err, ErrSchema) {
				t.Fatalf("mixed contract accepted: %v", err)
			}
			after, err := json.Marshal(restored)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("failed decode changed prior result", err)
			}
		})
	}
}

func TestGraphBindingKeepsDifferentRunsIndependent(t *testing.T) {
	document := Normalize(Document{Components: []Component{{PURL: "pkg:maven/g/library@1"}}})
	merged := Merge(Results{
		"run-a": {Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: "same-engine", RunID: "a"}, Document: document},
		"run-b": {Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: "same-engine", RunID: "b"}, Document: document},
	})
	if len(merged.Graphs) != 2 || len(merged.Nodes) != 2 || merged.Nodes[0].ID == merged.Nodes[1].ID {
		t.Fatal("independent executions collided")
	}
	if err := ValidateReferences(merged); err != nil {
		t.Fatal(err)
	}
}

func TestDirectOnlyKeepsExplicitUnknownBehindRemovedPath(t *testing.T) {
	project := Component{ID: "project", PURL: "pkg:maven/g/project@1"}
	bridge := Component{ID: "bridge", PURL: "pkg:maven/g/bridge@1"}
	transitive := Component{ID: "transitive", PURL: "pkg:maven/g/transitive@1"}
	unknown := Component{ID: "unknown", PURL: "pkg:maven/g/unknown@1"}
	root := Occurrence(project, Origin{}, "root", nil)
	root.Project = true
	a, b, c := Occurrence(bridge, Origin{}, "a", nil), Occurrence(transitive, Origin{}, "b", nil), Occurrence(unknown, Origin{}, "c", nil)
	c.Directness = DirectnessUnknown
	result, err := (Result{Document: Document{ProjectComponents: []Component{project}, Components: []Component{bridge, transitive, unknown}, Nodes: []Node{root, a, b, c}, Relations: []Relation{Dependency(root.ID, a.ID), Dependency(a.ID, b.ID), Dependency(b.ID, c.ID)}}}).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	view, err := result.ForScope(Scope{DirectOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != StatusPartial || len(view.Document.Components) != 2 || len(view.Document.Nodes) != 3 {
		t.Fatal("explicitly uncertain occurrence disappeared with a transitive path")
	}
}

func TestResolutionContextRejectsSecretValuesAndBadIdentity(t *testing.T) {
	for _, context := range []*ResolutionContext{
		{Policy: "test", Fingerprint: "invalid"},
		{Policy: "test", Fingerprint: strings.Repeat("a", 64), Maven: &MavenResolutionContext{Environment: MavenEnvironment{Properties: map[string]string{"token": "secret"}}}},
	} {
		if _, err := Marshal(Document{Resolution: context}); err == nil {
			t.Fatal("invalid public configuration was serialized")
		}
	}
}
