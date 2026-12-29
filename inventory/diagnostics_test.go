package inventory

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDiagnosticCoverageAndReadback(t *testing.T) {
	for _, tc := range []struct {
		name       string
		diagnostic Diagnostic
		incomplete bool
	}{
		{"policy", Diagnostic{Code: DiagnosticBuildDisabled, Category: DiagnosticPolicy, CoverageImpact: CoverageNone}, false},
		{"unknown profile", Diagnostic{Code: "mvn_profile_activation_unknown", Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete, POM: "parent.pom", Profile: "jdk", UnknownConditions: []string{"jdk"}, Message: "unknown; conservatively included"}, true},
		{"legacy", Diagnostic{Code: StatusPartial, Message: "legacy issue"}, true},
		{"unresolved dependency version", Diagnostic{Code: DiagnosticDependencyVersionUnresolved, Category: DiagnosticCoverage, CoverageImpact: CoverageIncomplete, Message: "actual dependency version is undetermined: example/library"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.diagnostic)
			if err != nil {
				t.Fatal(err)
			}
			var got Diagnostic
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.diagnostic) || got.Incomplete() != tc.incomplete {
				t.Fatalf("readback=%+v", got)
			}
		})
	}
}
