package mavenversion

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/winezer0/scago/inventory"
)

const (
	scenarioLimitMessage = "Maven target exploration budget exhausted"
	scenarioLimitDetails = "%s: %d resolutions, %d completed scenarios, %d pending hypotheses; coverage is incomplete"
)

// ErrScenarioLimit identifies budget exhaustion. Only this error may accompany
// completed results; cancellation, deadlines and native errors discard results.
var ErrScenarioLimit = errors.New(scenarioLimitMessage)

// ScenarioLimitError describes the unpublished frontier and completed results.
// PendingConditions contains hypotheses, not proof that any dependency is active.
type ScenarioLimitError struct {
	Attempts          int
	Completed         int
	Pending           int
	PendingConditions []string
}

func (e *ScenarioLimitError) Error() string {
	return fmt.Sprintf(scenarioLimitDetails, scenarioLimitMessage, e.Attempts, e.Completed, e.Pending)
}

func (e *ScenarioLimitError) Unwrap() error { return ErrScenarioLimit }

// Diagnostic reports task-wide coverage uncertainty; it cannot be hidden by a
// development-scope filter because unfinished hypotheses have unknown impact.
func (e *ScenarioLimitError) Diagnostic() inventory.Diagnostic {
	return inventory.Diagnostic{
		Code:              inventory.DiagnosticProfileExplorationLimited,
		Message:           e.Error(),
		Category:          inventory.DiagnosticCoverage,
		CoverageImpact:    inventory.CoverageIncomplete,
		UnknownConditions: slices.Clone(e.PendingConditions),
	}
}

// scenarioFrontier walks depth-first within a target, rotating across requested
// targets so a complex first JDK cannot consume every other target's budget.
type scenarioFrontier struct {
	groups [][]*Scenario
	cursor int
}

func (q *scenarioFrontier) add(target JDKTarget) {
	q.groups = append(q.groups, []*Scenario{{target: target, choices: map[string]bool{}}})
}

func (q *scenarioFrontier) pop() (int, *Scenario) {
	for range q.groups {
		group := q.cursor
		q.cursor = (q.cursor + 1) % len(q.groups)
		stack := q.groups[group]
		if len(stack) == 0 {
			continue
		}
		last := len(stack) - 1
		q.groups[group] = stack[:last]
		return group, stack[last]
	}
	return 0, nil
}

func (q *scenarioFrontier) limit(attempts, completed int) *ScenarioLimitError {
	limit := &ScenarioLimitError{Attempts: attempts, Completed: completed}
	for _, group := range q.groups {
		limit.Pending += len(group)
		for _, scenario := range group {
			limit.PendingConditions = append(limit.PendingConditions, strings.Join(scenario.Conditions(), " && "))
		}
	}
	slices.Sort(limit.PendingConditions)
	return limit
}

func (s *Scenario) clone() *Scenario {
	return &Scenario{target: s.target, os: s.os, choices: maps.Clone(s.choices)}
}

// expand partitions the remaining assignments into disjoint prefixes. Its last
// item is the all-inactive hypothesis, so LIFO reaches a complete graph first.
// Predicates observed only in a provisional property value are harmless: every
// hypothesis is replayed and new reads must settle before its graph is accepted.
func (q *scenarioFrontier) expand(group int, s *Scenario) {
	keys := make([]string, 0, len(s.unresolved))
	for key := range s.unresolved {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	base := s.clone()
	for _, key := range keys {
		active := base.clone()
		active.choices[key] = true
		if active.restrict(key, true) {
			q.groups[group] = append(q.groups[group], active)
		}
		base.choices[key] = false
		if !base.restrict(key, false) {
			return
		}
	}
	q.groups[group] = append(q.groups[group], base)
}

// Explore completes native hypotheses before expanding siblings. It returns
// only completed graphs with matching conditions. At the budget boundary those
// graphs accompany ScenarioLimitError and callers must publish partial coverage.
// Every returned path remains conditional when exploration is incomplete.
// Errors from run, cancellation and deadlines return no graphs. Native state
// retained by a completed result must not be mutated by subsequent runs.
// limits applies to this invocation only; zero fields select SDK defaults.
// Invalid limits return before run is called.
func Explore[T any](ctx context.Context, targets []JDKTarget, limits inventory.MavenExplorationLimits, run func(context.Context) (T, error)) ([]T, [][]string, error) {
	limits = limits.Defaults()
	if err := limits.Validate(); err != nil {
		return nil, nil, err
	}
	var values []T
	var conditions [][]string
	queue := scenarioFrontier{}
	seenTargets := map[string]bool{}
	fallback := false
	for _, target := range targets {
		queue.add(target)
		seenTargets[target.Label()] = true
		fallback = fallback || target.Label() == ProductionJDKs().Label()
	}
	attempts := 0
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if attempts >= limits.MaxAttempts || len(values) >= limits.MaxCompleted {
			limit := queue.limit(attempts, len(values))
			if limit.Pending > 0 {
				return values, conditions, limit
			}
		}
		group, s := queue.pop()
		if s == nil {
			return values, conditions, nil
		}
		attempts++
		s.os, _ = ctx.Value(targetOSKey{}).(inventory.MavenOS)
		value, err := run(context.WithValue(ctx, scenarioKey{}, s))
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if err != nil {
			return nil, nil, err
		}
		if fallback {
			versions := make([]string, 0, len(s.candidates))
			for v := range s.candidates {
				versions = append(versions, v)
			}
			slices.Sort(versions)
			for _, v := range versions {
				target, parseErr := TargetJDK(v)
				if parseErr != nil || seenTargets[target.Label()] || target.set.intersection(ProductionJDKs().set).Empty() {
					continue
				}
				seenTargets[target.Label()] = true
				queue.add(target)
			}
		}
		if s.pending == "" {
			values = append(values, value)
			conditions = append(conditions, s.Conditions())
			continue
		}
		queue.expand(group, s)
	}
}
