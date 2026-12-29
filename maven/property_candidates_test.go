package maven

import (
	"context"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

func TestIdentityProofIsConservativeAndDoesNotExplore(t *testing.T) {
	targets, err := mavenversion.Targets("17", "")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = mavenversion.Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) (bool, error) {
		scenario := mavenversion.ScenarioFrom(ctx)
		fallback := &modelProperty{value: "one"}
		selected := &modelProperty{conditional: &mavenversion.ConditionalProperty[*modelProperty]{Scenario: scenario, Conditions: []mavenversion.ActivationCondition{mavenversion.OSActivation(mavenversion.OSFamily, "linux")}, Value: &modelProperty{value: "two"}, Fallback: fallback}}
		m := &effectiveModel{properties: map[string]*modelProperty{"selected": selected, "cycle": {value: "${cycle}"}, "nested": {value: "${selected}"}, "empty": {value: ""}, "spaces": {value: " a "}, "lifecycle": {evaluate: func() *modelProperty { t.Fatal("identity proof invoked lifecycle callback"); return nil }}}, systemProperties: map[string]*modelProperty{"system": {value: "known"}}}
		for _, test := range []struct {
			name, left, right string
			possible          bool
		}{
			{"overlap", "prefix-${selected}", "prefix-two", true},
			{"disjoint", "prefix-${nested}", "prefix-three", false},
			{"correlation overapproximation", "${selected}-${selected}", "one-two", true},
			{"missing", "${missing}", "anything", true},
			{"cycle", "${cycle}", "anything", true},
			{"lifecycle", "${lifecycle}", "anything", true},
			{"empty", "${empty}one", "one", true},
			{"internal whitespace", "x${spaces}y", "xay", false},
			{"system property", "${system}", "different", false},
			{"bounded work", strings.Repeat("${selected}", maxPropertySubstitutions+1), "anything", true},
		} {
			t.Run(test.name, func(t *testing.T) {
				if got := m.valuesCouldOverlap(test.left, test.right); got != test.possible {
					t.Fatalf("possibility=%t want=%t", got, test.possible)
				}
			})
		}
		if scenario.PendingCondition() != "" {
			t.Fatal("read-only proof requested exploration")
		}
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
