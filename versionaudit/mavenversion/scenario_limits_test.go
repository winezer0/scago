package mavenversion

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestScenarioBudgetRetainsOnlyCompletedResults(t *testing.T) {
	values, conditions, err := Explore(context.Background(), []JDKTarget{ProductionJDKs()}, inventory.MavenExplorationLimits{}, func(ctx context.Context) (int, error) {
		scenario := ScenarioFrom(ctx)
		mask := 0
		for i := 0; i < 8; i++ {
			if scenario.Choose(fmt.Sprintf("file:%d", i)) {
				mask |= 1 << i
			}
		}
		if scenario.PendingCondition() != "" {
			return -1, nil
		}
		return mask, nil
	})
	var limit *ScenarioLimitError
	if !errors.Is(err, ErrScenarioLimit) || !errors.As(err, &limit) {
		t.Fatalf("err=%v", err)
	}
	if len(values) != inventory.DefaultMavenMaxCompleted || len(values) != len(conditions) || limit.Completed != len(values) || limit.Attempts > inventory.DefaultMavenMaxAttempts || limit.Pending == 0 {
		t.Fatalf("values=%v conditions=%v limit=%+v", values, conditions, limit)
	}
	for i, value := range values {
		if value < 0 || len(conditions[i]) != 9 {
			t.Fatalf("published draft: %d %v", value, conditions[i])
		}
	}
	diagnostic := limit.Diagnostic()
	if diagnostic.Code != inventory.DiagnosticProfileExplorationLimited || !diagnostic.IncompleteForScope(true) || len(diagnostic.UnknownConditions) == 0 {
		t.Fatalf("diagnostic=%+v", diagnostic)
	}
}

func TestScenarioBudgetWithoutCompletedResults(t *testing.T) {
	calls := 0
	values, conditions, err := Explore(context.Background(), []JDKTarget{ProductionJDKs()}, inventory.MavenExplorationLimits{}, func(ctx context.Context) (int, error) {
		ScenarioFrom(ctx).Choose(fmt.Sprintf("new:%d", calls))
		calls++
		return -1, nil
	})
	if !errors.Is(err, ErrScenarioLimit) || values != nil || conditions != nil {
		t.Fatalf("values=%v conditions=%v err=%v", values, conditions, err)
	}
}

func TestScenarioBatchedReadsCompleteBeforeExpanding(t *testing.T) {
	firstCompletedAt, calls := 0, 0
	values, _, err := Explore(context.Background(), []JDKTarget{ProductionJDKs()}, inventory.MavenExplorationLimits{}, func(ctx context.Context) (int, error) {
		calls++
		scenario := ScenarioFrom(ctx)
		for i := 0; i < 100; i++ {
			scenario.Choose(fmt.Sprintf("flag:%03d", i))
		}
		if firstCompletedAt == 0 && scenario.PendingCondition() == "" {
			firstCompletedAt = calls
		}
		return calls, nil
	})
	if !errors.Is(err, ErrScenarioLimit) || len(values) != inventory.DefaultMavenMaxCompleted || firstCompletedAt != 2 {
		t.Fatalf("completed=%d first=%d calls=%d err=%v", len(values), firstCompletedAt, calls, err)
	}
}

func TestScenarioBatchedReadsPreserveEveryAssignment(t *testing.T) {
	for _, count := range []int{3, 4} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			values, _, err := Explore(context.Background(), []JDKTarget{ProductionJDKs()}, inventory.MavenExplorationLimits{}, func(ctx context.Context) (int, error) {
				mask := 0
				for i := 0; i < count; i++ {
					if ScenarioFrom(ctx).Choose(fmt.Sprintf("flag:%d", i)) {
						mask |= 1 << i
					}
				}
				return mask, nil
			})
			if err != nil || len(values) != 1<<count {
				t.Fatalf("values=%v err=%v", values, err)
			}
			seen := map[int]bool{}
			for _, value := range values {
				seen[value] = true
			}
			if len(seen) != 1<<count {
				t.Fatalf("duplicate or missing assignments: %v", values)
			}
		})
	}
}

func TestScenarioBudgetDoesNotMaskExecutionFailures(t *testing.T) {
	for _, mode := range []string{"cancel", "deadline", "native"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cause := errors.New("native failure")
			if mode == "deadline" {
				cause = context.DeadlineExceeded
			}
			completed := 0
			values, conditions, err := Explore(ctx, []JDKTarget{ProductionJDKs()}, inventory.MavenExplorationLimits{}, func(branch context.Context) (int, error) {
				scenario := ScenarioFrom(branch)
				scenario.Choose("choice")
				if scenario.PendingCondition() == "" {
					completed++
					if completed == 2 {
						if mode == "cancel" {
							cancel()
							return 2, nil
						}
						return 2, cause
					}
				}
				return 1, nil
			})
			if mode == "cancel" {
				cause = context.Canceled
			}
			if !errors.Is(err, cause) || values != nil || conditions != nil {
				t.Fatalf("values=%v conditions=%v err=%v", values, conditions, err)
			}
		})
	}
}

func TestScenarioFrontierAdvancesAllTargets(t *testing.T) {
	targets, _ := Targets("8,21", "")
	values, conditions, err := Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) (int, error) {
		scenario := ScenarioFrom(ctx)
		for i := 0; i < 8; i++ {
			scenario.Choose(fmt.Sprintf("flag:%d", i))
		}
		return 1, nil
	})
	if !errors.Is(err, ErrScenarioLimit) || len(values) == 0 {
		t.Fatalf("values=%v err=%v", values, err)
	}
	seen := map[string]bool{}
	for _, condition := range conditions {
		seen[condition[0]] = true
	}
	if !seen["Java 8"] || !seen["Java 21"] {
		t.Fatalf("starved target: %v", seen)
	}
}

func TestInvalidLegacyPatchAndOverflow(t *testing.T) {
	for _, input := range []string{"8.0.402", "9223372036854775807", "999999999999999999999999", "17.9223372036854775807"} {
		if _, err := Targets(input, ""); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
}

func TestConfiguredExplorationPreservesCoverageAndBoundaries(t *testing.T) {
	for _, test := range []struct {
		name      string
		limits    inventory.MavenExplorationLimits
		completed int
		limited   bool
	}{
		{"one completed", inventory.MavenExplorationLimits{MaxCompleted: 1}, 1, true},
		{"all at exact boundary", inventory.MavenExplorationLimits{MaxCompleted: 8}, 8, false},
		{"attempt boundary", inventory.MavenExplorationLimits{MaxAttempts: 1}, 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			values, conditions, err := Explore(context.Background(), []JDKTarget{ProductionJDKs()}, test.limits, func(ctx context.Context) (int, error) {
				value := 0
				for i := range 3 {
					if ScenarioFrom(ctx).Choose(fmt.Sprintf("choice:%d", i)) {
						value |= 1 << i
					}
				}
				return value, nil
			})
			if len(values) != test.completed || len(conditions) != len(values) || errors.Is(err, ErrScenarioLimit) != test.limited {
				t.Fatalf("values=%v conditions=%v err=%v", values, conditions, err)
			}
			seen := map[int]bool{}
			for _, value := range values {
				if seen[value] {
					t.Fatal("duplicate scenario")
				}
				seen[value] = true
			}
		})
	}
	called := false
	_, _, err := Explore(context.Background(), []JDKTarget{ProductionJDKs()}, inventory.MavenExplorationLimits{MaxAttempts: -1}, func(context.Context) (int, error) {
		called = true
		return 0, nil
	})
	if err == nil || called {
		t.Fatal("invalid limits reached native resolution")
	}
}
