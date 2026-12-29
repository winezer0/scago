package mavenversion

import (
	"context"
	"github.com/winezer0/scago/inventory"
	"testing"
)

func TestActivationTargetFacts(t *testing.T) {
	tests := []struct {
		name       string
		conditions []ActivationCondition
		graphs     int
		forbidBoth bool
	}{
		{"same environment", []ActivationCondition{PropertyActivation("env.CI", ""), PropertyActivation("env.CI", "")}, 2, false},
		{"environment values", []ActivationCondition{PropertyActivation("env.CI", "one"), PropertyActivation("env.CI", "two")}, 3, true},
		{"environment negation", []ActivationCondition{PropertyActivation("env.CI", ""), PropertyActivation("!env.CI", "")}, 2, true},
		{"environment presence", []ActivationCondition{PropertyActivation("env.CI", "one"), PropertyActivation("!env.CI", "")}, 3, true},
		{"architectures", []ActivationCondition{OSActivation("arch", "AMD64"), OSActivation("arch", "aarch64")}, 3, true},
		{"OS negation", []ActivationCondition{OSActivation("name", "Linux"), OSActivation("name", "!linux")}, 2, true},
		{"disjoint families", []ActivationCondition{OSActivation("family", "windows"), OSActivation("family", "unix")}, 3, true},
		{"overlapping families", []ActivationCondition{OSActivation("family", "mac"), OSActivation("family", "unix")}, 4, false},
		{"file complements", []ActivationCondition{FileActivation("g:a:1", "flag", false), FileActivation("g:a:1", "flag", true)}, 2, true},
		{"file owners", []ActivationCondition{FileActivation("g:a:1", "flag", false), FileActivation("g:b:1", "flag", false)}, 4, false},
		{"opaque OS regex", []ActivationCondition{OSActivation("version", "regex:.*"), OSActivation("version", "10")}, 4, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			targets, err := Targets("21", "")
			if err != nil {
				t.Fatal(err)
			}
			results, _, err := Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) ([]bool, error) {
				s := ScenarioFrom(ctx)
				var result []bool
				for _, c := range tt.conditions {
					result = append(result, s.Activate(c))
				}
				return result, nil
			})
			if err != nil || len(results) != tt.graphs {
				t.Fatalf("graphs=%v want=%d err=%v", results, tt.graphs, err)
			}
			for _, r := range results {
				if tt.forbidBoth && r[0] && r[1] {
					t.Fatalf("impossible target published: %v", r)
				}
			}
			for i := range tt.conditions {
				seen := false
				for _, r := range results {
					seen = seen || r[i]
				}
				if !seen {
					t.Fatalf("possible activation %d lost: %v", i, results)
				}
			}
		})
	}
}

func TestActivationKnownFalseVetoAndReadonly(t *testing.T) {
	targets, _ := Targets("21", "")
	runs := 0
	results, _, err := Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) (bool, error) {
		runs++
		s := ScenarioFrom(ctx)
		if s.Activate(FileActivation("pom.xml", "flag", false), FileActivation("pom.xml", "flag", true)) {
			t.Fatal("contradictory file conjunction activated")
		}
		if possible, certain := s.EvaluateActivation(JDKActivation("[invalid")); !possible || certain {
			t.Fatal("unsupported predicate must remain possible and unknown")
		}
		return s.Activate(PropertyActivation("env.CI", ""), JDKActivation("[7,17)")), nil
	})
	if err != nil || runs != 1 || len(results) != 1 || results[0] {
		t.Fatalf("false conjunction caused branches: runs=%d results=%v err=%v", runs, results, err)
	}
}
