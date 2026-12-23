package inventory

import (
	"reflect"
	"testing"
)

func TestAggregateDiagnosticsPreservesCoverage(t *testing.T) {
	dev := Diagnostic{Code: DiagnosticProfileActivationUnknown, POM: "g:parent:1", Profile: "jdk", CoverageImpact: CoverageIncomplete, AttributionComplete: true, Occurrences: []DiagnosticOccurrence{{NodeRef: "test", Scope: ScopeDevelopment}}}
	prod := dev
	prod.Occurrences = []DiagnosticOccurrence{{NodeRef: "runtime"}}
	unknown := dev
	unknown.AttributionComplete = false
	other := dev
	other.POM = "g:other:1"
	for _, test := range []struct {
		name       string
		input      []Diagnostic
		count      int
		incomplete bool
	}{
		{"development only", []Diagnostic{dev, dev}, 1, false},
		{"shared production", []Diagnostic{dev, prod}, 1, true},
		{"unknown attribution", []Diagnostic{dev, unknown}, 1, true},
		{"different owner", []Diagnostic{dev, other}, 2, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := AggregateDiagnostics(test.input)
			if len(got) != test.count || got[0].IncompleteForScope(true) != test.incomplete {
				t.Fatalf("unexpected coverage: %+v", got)
			}
			reversed := append([]Diagnostic(nil), test.input...)
			for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
				reversed[i], reversed[j] = reversed[j], reversed[i]
			}
			if !reflect.DeepEqual(got, AggregateDiagnostics(reversed)) {
				t.Fatal("aggregation depends on input order")
			}
		})
	}
}

func TestAggregateDiagnosticsCanonicalEvidenceAndReadback(t *testing.T) {
	first := Diagnostic{Code: DiagnosticProfileActivationUnknown, POM: "g:parent:1", UnknownConditions: []string{"os", "jdk"}, Evidence: []Reference{{NodeID: "z"}, {NodeID: "a"}}, Occurrences: []DiagnosticOccurrence{{NodeRef: "n", Evidence: []Reference{{NodeID: "z"}, {NodeID: "a"}}}}, AttributionComplete: true, CoverageImpact: CoverageIncomplete}
	second := first
	second.UnknownConditions = []string{"jdk", "os"}
	second.Evidence = []Reference{{NodeID: "a"}, {NodeID: "z"}}
	second.Occurrences = []DiagnosticOccurrence{{NodeRef: "n", Evidence: second.Evidence}}
	got := AggregateDiagnostics([]Diagnostic{first, second})
	if len(got) != 1 || len(got[0].Occurrences) != 1 || len(got[0].Evidence) != 2 || got[0].OccurrenceCount != 2 {
		t.Fatalf("aggregation lost or duplicated evidence: %+v", got)
	}
	if !reflect.DeepEqual(got, AggregateDiagnostics([]Diagnostic{second, first})) || !reflect.DeepEqual(got, AggregateDiagnostics(got)) {
		t.Fatal("aggregation is not stable or idempotent")
	}
	// No graph reference is asserted by this synthetic diagnostic fixture.
	got[0].Occurrences[0].NodeRef = ""
	data, err := Marshal(Document{Diagnostics: got})
	if err != nil {
		t.Fatal(err)
	}
	read, err := Unmarshal(data)
	if err != nil || !reflect.DeepEqual(got, read.Diagnostics) {
		t.Fatalf("readback lost evidence: %+v %v", read.Diagnostics, err)
	}
}
