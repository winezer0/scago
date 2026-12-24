package mavenversion

import (
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestProfileDecisionRetainsUnknownAndExcludedEvidence(t *testing.T) {
	s := &Scenario{target: ProductionJDKs(), choices: map[string]bool{}}
	for _, tc := range []struct {
		expression string
		incomplete bool
	}{
		{"1.4", false}, {"[1.7,)", false}, {"${jdk.version}", true}, {"[future,)", true}, {"[17", true},
	} {
		t.Run(tc.expression, func(t *testing.T) {
			d := s.ProfileDecision("pom.xml", "test", tc.expression, false)
			if (d.CoverageImpact == inventory.CoverageIncomplete) != tc.incomplete || len(d.Evidence) != 1 || d.Evidence[0].OriginalName != tc.expression || d.POM != "pom.xml" || d.Profile != "test" {
				t.Fatalf("diagnostic=%+v", d)
			}
		})
	}
	if _, err := Targets("17", "unknown-policy"); err == nil {
		t.Fatal("unsupported policy accepted")
	}
}
