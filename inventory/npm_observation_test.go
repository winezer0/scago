package inventory

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestNPMOverrideObservations(t *testing.T) {
	for _, tc := range []struct {
		name, raw    string
		root         bool
		count        int
		status, code string
	}{
		{"absent", "", true, 0, "", ""},
		{"empty", "{}", true, 0, "", ""},
		{"null", "null", true, 0, "", ""},
		{"nested", `{"parent@^2":{".":"2.1.0","leaf":"$leaf"},"other":"npm:replacement@1"}`, true, 2, NPMOverrideUnverified, DiagnosticNPMOverrideUnverified},
		{"workspace", `{"leaf":"9"}`, false, 1, NPMOverrideIgnored, DiagnosticNPMOverrideIgnored},
		{"unsupported", `["leaf"]`, true, 1, NPMOverrideUnverified, DiagnosticNPMOverrideUnverified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, issues := NPMOverrideObservations(json.RawMessage(tc.raw), "package.json", tc.root)
			if len(d) != tc.count || len(issues) != tc.count {
				t.Fatalf("observations=%+v issues=%+v", d, issues)
			}
			for i, rule := range d {
				if rule.Kind != DecisionOverride || rule.Effective != "" || rule.Context[NPMOverrideStatus] != tc.status || !json.Valid(rule.Native) {
					t.Fatalf("rule=%+v", rule)
				}
				if issues[i].Code != tc.code || issues[i].Incomplete() || rule.Evidence[0].Location.Path != "package.json" || rule.Evidence[0].Location.Line != nil {
					t.Fatalf("issue=%+v", issues[i])
				}
			}
			copy, copyIssues := NPMOverrideObservations(json.RawMessage(tc.raw), "package.json", tc.root)
			if !reflect.DeepEqual(d, copy) || !reflect.DeepEqual(issues, copyIssues) {
				t.Fatal("unstable observations")
			}
		})
	}
}
