package inventory

import "testing"

func TestNormalizeDiagnosticsRetainsOwnersAndOwnsSlices(t *testing.T) {
	first := Diagnostic{Code: DiagnosticProfileActivationUnknown, POM: "g:a:1", UnknownConditions: []string{"jdk"}, Evidence: []Reference{{AnalyzerID: "a"}}}
	other := first
	other.POM = "g:b:1"
	input := []Diagnostic{first, first, other}
	got := NormalizeDiagnostics(input)
	if len(got) != 2 || got[1].POM != other.POM {
		t.Fatalf("diagnostic owners lost: %+v", got)
	}
	bound := WithOrigin(Document{Diagnostics: input}, Origin{AnalyzerID: "actual", RunID: "run"})
	bound.Diagnostics[0].UnknownConditions[0] = "changed"
	if first.Evidence[0].AnalyzerID != "a" || first.UnknownConditions[0] != "jdk" || len(bound.Diagnostics) != 2 {
		t.Fatalf("caller diagnostics mutated: %+v", first)
	}
}
