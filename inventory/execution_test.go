package inventory

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestNewResultPreservesProducerOutcomeAndUnknownCoverage(t *testing.T) {
	for _, test := range []struct {
		name         string
		facts        bool
		execution    Execution
		status, code string
	}{
		{"unknown coverage", true, Execution{}, StatusPartial, DiagnosticCoverageUnknown},
		{"unknown empty", false, Execution{}, StatusPartial, DiagnosticCoverageUnknown},
		{"reported complete", true, Execution{Status: StatusComplete}, StatusComplete, ""},
		{"reported partial", true, Execution{Status: StatusPartial}, StatusPartial, ""},
		{"failed without facts", false, Execution{Error: errors.New("source unavailable")}, StatusFailed, DiagnosticExecutionFailed},
		{"failed with facts", true, Execution{Status: StatusComplete, Error: errors.New("source unavailable")}, StatusPartial, DiagnosticExecutionFailed},
		{"coverage gap", true, Execution{Status: StatusComplete, Diagnostics: []Diagnostic{{Code: "metadata-gap", CoverageImpact: CoverageIncomplete}}}, StatusPartial, "metadata-gap"},
	} {
		t.Run(test.name, func(t *testing.T) {
			document := Document{Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: "external"}}
			if test.facts {
				document.Components = []Component{{PURL: "pkg:nuget/library@1.0.0", Context: map[string]string{"target_framework": "net8.0"}}}
			}
			result, err := NewResult(document, test.execution)
			if err != nil || result.Status != test.status {
				t.Fatalf("outcome: %+v %v", result, err)
			}
			if result.Document.Resolution != nil || result.Document.Analysis != nil {
				t.Fatal("invented native analysis context")
			}
			if test.code != "" && (len(result.AllDiagnostics()) != 1 || result.AllDiagnostics()[0].Code != test.code) {
				t.Fatalf("diagnostics: %+v", result.AllDiagnostics())
			}
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var read Result
			if err := json.Unmarshal(data, &read); err != nil || read.Status != test.status {
				t.Fatalf("readback: %+v %v", read, err)
			}
			view, err := read.ForScope(Scope{ExcludeDev: true, DirectOnly: true, ExcludeTools: true})
			if err != nil {
				t.Fatal(err)
			}
			if test.code == DiagnosticExecutionFailed && view.Status != test.status {
				t.Fatal("scope erased execution failure")
			}
			if test.facts {
				document.Components[0].Context["target_framework"] = "changed"
				if read.Document.Components[0].Context["target_framework"] != "net8.0" || result.Document.Components[0].Context["target_framework"] != "net8.0" {
					t.Fatal("published result aliases producer")
				}
			}
		})
	}
}

func TestNewResultRejectsInvalidContract(t *testing.T) {
	for _, test := range []struct {
		name      string
		document  Document
		execution Execution
	}{
		{"old schema", Document{SchemaVersion: "1.2"}, Execution{}},
		{"unknown status", Document{}, Execution{Status: "success"}},
		{"unknown status with producer error", Document{}, Execution{Status: "success", Error: errors.New("source failed")}},
		{"failed with facts", Document{Components: []Component{{PURL: "pkg:npm/library@1"}}}, Execution{Status: StatusFailed}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewResult(test.document, test.execution); err == nil {
				t.Fatal("invalid contract accepted")
			}
		})
	}
}

func TestGenericResolverContextHasNoMavenRequirements(t *testing.T) {
	document := Document{Resolution: &ResolutionContext{Policy: "external-nuget/v1", Fingerprint: strings.Repeat("a", 64), SourcePath: "packages.lock.json"}}
	result, err := NewResult(document, Execution{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"maven"`) {
		t.Fatal("Maven inputs fabricated for NuGet")
	}
	var read Result
	if err := json.Unmarshal(data, &read); err != nil || read.Document.Resolution.Maven != nil {
		t.Fatalf("generic context: %+v %v", read, err)
	}
}

func TestResolverContextRejectsUnpublishedFlatDraft(t *testing.T) {
	for _, field := range []string{`"environment":{}`, `"workspace":true`, `"maven":{"environment":{"new_fact":"unknown"}}`} {
		t.Run(field, func(t *testing.T) {
			original := ResolutionContext{Policy: "keep"}
			data := `{"policy":"external/v1","fingerprint":"` + strings.Repeat("a", 64) + `",` + field + `}`
			if err := json.Unmarshal([]byte(data), &original); err == nil || original.Policy != "keep" {
				t.Fatal("unsupported context silently lost inputs or changed the receiver")
			}
		})
	}
}

// An omitted in-memory status has the same meaning at every publishing boundary.
func TestMissingStatusRemainsUnknownAcrossBoundaries(t *testing.T) {
	for _, facts := range []bool{false, true} {
		for _, boundary := range []string{"normalize", "constructor", "marshal", "scope"} {
			t.Run(fmt.Sprintf("%s/facts=%v", boundary, facts), func(t *testing.T) {
				input := Result{Document: Document{}}
				if facts {
					input.Document.Components = []Component{{PURL: "pkg:npm/library@1", Direct: true}}
				}
				var got Result
				var err error
				switch boundary {
				case "normalize":
					got, err = input.Normalize()
				case "constructor":
					got, err = NewResult(input.Document, Execution{})
				case "marshal":
					var data []byte
					data, err = json.Marshal(input)
					if err == nil {
						err = json.Unmarshal(data, &got)
					}
				case "scope":
					got, err = input.ForScope(Scope{ExcludeDev: true, ExcludeTools: true, DirectOnly: true})
				}
				if err != nil {
					t.Fatal(err)
				}
				for repeat := 0; repeat < 3; repeat++ {
					if got.Status != StatusPartial || len(got.AllDiagnostics()) != 1 || got.AllDiagnostics()[0].Code != DiagnosticCoverageUnknown {
						t.Fatalf("unknown coverage changed: %+v", got)
					}
					if len(got.Document.Components) != len(input.Document.Components) {
						t.Fatal("unknown coverage erased facts")
					}
					got, err = got.Normalize()
					if err != nil {
						t.Fatal(err)
					}
				}
				if input.Status != "" || len(input.Diagnostics) != 0 {
					t.Fatal("publishing mutated input")
				}
				data, err := json.Marshal(got)
				if err != nil {
					t.Fatal(err)
				}
				var wire map[string]json.RawMessage
				if err := json.Unmarshal(data, &wire); err != nil {
					t.Fatal(err)
				}
				delete(wire, "status")
				data, err = json.Marshal(wire)
				if err != nil {
					t.Fatal(err)
				}
				preserved := got
				if err := json.Unmarshal(data, &preserved); err == nil || preserved.Status != StatusPartial {
					t.Fatal("invalid stored status accepted or receiver mutated")
				}
			})
		}
	}
}
