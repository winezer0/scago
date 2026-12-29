package mavenversion

import (
	"context"
	"github.com/winezer0/scago/inventory"
	"slices"
	"testing"
)

func TestConditionalPropertyRead(t *testing.T) {
	targets, _ := Targets("21", "")
	for _, read := range []bool{false, true} {
		results, _, err := Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) (string, error) {
			s := ScenarioFrom(ctx)
			var value *ConditionalProperty[string]
			for i := 0; i < 100; i++ {
				value = &ConditionalProperty[string]{Scenario: s, Conditions: []ActivationCondition{PropertyActivation("env.CI", "")}, Value: "2", Fallback: "1", Earlier: value}
			}
			if read {
				return value.Read(), nil
			}
			return "unused", nil
		})
		want := 1
		if read {
			want = 2
		}
		if err != nil || len(results) != want {
			t.Fatalf("read=%t values=%v err=%v", read, results, err)
		}
		if read && !(results[0] == "1" && results[1] == "2") {
			t.Fatalf("fallback/order lost: %v", results)
		}
	}
}

func TestConditionalPropertyDefaultSuppression(t *testing.T) {
	targets, _ := Targets("21", "")
	results, _, err := Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) (string, error) {
		scenario := ScenarioFrom(ctx)
		a := []ActivationCondition{PropertyActivation("env.A", "")}
		b := []ActivationCondition{PropertyActivation("env.B", "")}
		override := &ConditionalProperty[string]{Scenario: scenario, Conditions: a, Value: "2", Fallback: "1"}
		fallback := &ConditionalProperty[string]{Scenario: scenario, Unless: [][]ActivationCondition{a, b}, Value: "9", Earlier: override}
		return fallback.Read(), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(results)
	if !slices.Equal(slices.Compact(results), []string{"1", "2", "9"}) {
		t.Fatalf("default/override values=%v", results)
	}
}

func TestConditionalPropertyKnownSuppressionDoesNotFork(t *testing.T) {
	targets, _ := Targets("21", "")
	results, _, err := Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) (string, error) {
		scenario := ScenarioFrom(ctx)
		value := &ConditionalProperty[string]{
			Scenario: scenario,
			Unless:   [][]ActivationCondition{{PropertyActivation("env.UNUSED", "")}, {}},
			Value:    "default", Fallback: "base",
		}
		return value.Read(), nil
	})
	if err != nil || !slices.Equal(results, []string{"base"}) {
		t.Fatalf("values=%v err=%v", results, err)
	}
}

func TestConditionalPropertyInactiveOverrideDoesNotReadSuppression(t *testing.T) {
	targets, _ := Targets("21", "")
	results, _, err := Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) (string, error) {
		value := &ConditionalProperty[string]{
			Scenario:   ScenarioFrom(ctx),
			Conditions: []ActivationCondition{JDKActivation("[8,9)")},
			Unless:     [][]ActivationCondition{{PropertyActivation("env.UNUSED", "")}},
			Value:      "override", Fallback: "base",
		}
		return value.Read(), nil
	})
	if err != nil || !slices.Equal(results, []string{"base"}) {
		t.Fatalf("values=%v err=%v", results, err)
	}
}
