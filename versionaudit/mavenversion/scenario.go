package mavenversion

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/winezer0/scago/inventory"
)

const (
	JDKConditionPrefix   = "jdk="
	maximumScenarios     = 128
	scenarioLimitMessage = "Maven target analysis exceeds 128 conditional branches; specify a target JDK or profiles"
)

// ErrScenarioLimit prevents silently publishing an arbitrarily truncated graph.
var ErrScenarioLimit = errors.New(scenarioLimitMessage)

type scenarioKey struct{}

// Scenario owns one satisfiable hypothesis. Engines rebuild native models per
// hypothesis so version mediation never crosses mutually exclusive profiles.
type Scenario struct {
	mu         sync.Mutex
	target     JDKTarget
	choices    map[string]bool
	pending    string
	candidates map[string]bool
}

// ScenarioFrom returns the execution-local hypothesis, if conditional analysis
// was requested. It must never be stored in process-global configuration.
func ScenarioFrom(ctx context.Context) *Scenario {
	if ctx == nil {
		return nil
	}
	s, _ := ctx.Value(scenarioKey{}).(*Scenario)
	return s
}

// Candidates keeps declared Java versions as additional hypotheses. They never
// narrow the production fallback or override an explicit task target.
func (s *Scenario) Candidates(versions []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.candidates == nil {
		s.candidates = map[string]bool{}
	}
	for _, v := range versions {
		s.candidates[v] = true
	}
}

// JDK chooses a profile predicate or requests a separate native resolution.
func (s *Scenario) JDK(expression string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	expression = strings.TrimSpace(expression)
	negative := false
	for strings.HasPrefix(expression, "!") {
		negative = !negative
		expression = strings.TrimPrefix(expression, "!")
	}
	key := JDKConditionPrefix + expression
	if choice, ok := s.choices[key]; ok {
		return choice != negative
	}
	possible, certain := s.target.Match(expression)
	if !possible {
		return negative
	}
	if certain {
		return !negative
	}
	if s.pending == "" || key < s.pending {
		s.pending = key
	}
	return false // This draft result is discarded before publication.
}

// Choose separates unresolved OS/file/property predicates without consulting
// the scanning host. Keys must include the declaring POM and original condition.
func (s *Scenario) Choose(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if choice, ok := s.choices[key]; ok {
		return choice
	}
	if s.pending == "" || key < s.pending {
		s.pending = key
	}
	return false
}

// Conditions returns a stable conjunction for one completed native graph.
func (s *Scenario) Conditions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := make([]string, 0, len(s.choices))
	for key, value := range s.choices {
		if !value {
			key = "!(" + key + ")"
		}
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return append([]string{s.target.Label()}, keys...)
}

// Explore runs native analysis independently for every discovered hypothesis.
// Drafts are discarded if an unresolved predicate is encountered. Publish must
// not retain pointers to mutable engine state from later runs.
func Explore[T any](ctx context.Context, targets []JDKTarget, run func(context.Context) (T, error)) ([]T, [][]string, error) {
	var values []T
	var conditions [][]string
	var queue []*Scenario
	for _, target := range targets {
		queue = append(queue, &Scenario{target: target, choices: map[string]bool{}})
	}
	attempts := 0
	seenTargets := map[string]bool{}
	fallback := false
	for _, t := range targets {
		seenTargets[t.Label()] = true
		fallback = fallback || t.Label() == "Java >=7"
	}
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if attempts >= maximumScenarios {
			return nil, nil, ErrScenarioLimit
		}
		attempts++
		s := queue[0]
		queue = queue[1:]
		value, err := run(context.WithValue(ctx, scenarioKey{}, s))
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
				t, parseErr := TargetJDK(v)
				if parseErr != nil || seenTargets[t.Label()] {
					continue
				}
				intersection := t.set.intersection(ProductionJDKs().set)
				if intersection.Empty() {
					continue
				}
				seenTargets[t.Label()] = true
				queue = append(queue, &Scenario{target: t, choices: map[string]bool{}})
			}
		}
		if s.pending == "" {
			values = append(values, value)
			conditions = append(conditions, s.Conditions())
			continue
		}
		for _, chosen := range []bool{false, true} {
			next := &Scenario{target: s.target, choices: maps.Clone(s.choices)}
			next.choices[s.pending] = chosen
			if next.restrict(s.pending, chosen) {
				queue = append(queue, next)
			}
		}
	}
	return values, conditions, nil
}

func (s *Scenario) restrict(key string, chosen bool) bool {
	if !strings.HasPrefix(key, JDKConditionPrefix) {
		return true
	}
	expression := strings.TrimPrefix(key, JDKConditionPrefix)
	if strings.HasPrefix(expression, "!") {
		expression = strings.TrimPrefix(expression, "!")
		chosen = !chosen
	}
	if strings.HasPrefix(expression, "[") || strings.HasPrefix(expression, "(") {
		if !supportedJDKRange(expression) {
			return true
		}
		if chosen {
			constraint, err := targetRange(expression)
			if err != nil {
				return true
			}
			x := s.target.set.intersection(constraint.set)
			if x.Empty() {
				return false
			}
			s.target.set = x
		} else if !s.excludeRange(expression) {
			return false
		}
	} else {
		if chosen && targetVersionPattern.MatchString(expression) {
			parts := strings.Split(expression, ".")
			lower := parts[0]
			rangeExpression := "[" + lower + ",)"
			if len(parts) > 1 {
				major, err := strconv.Atoi(lower)
				if err == nil {
					rangeExpression = "[" + lower + "," + strconv.Itoa(major+1) + ")"
				}
			}
			if constraint, err := targetRange(rangeExpression); err == nil {
				x := s.target.set.intersection(constraint.set)
				if x.Empty() {
					return false
				}
				s.target.set = x
			}
		}
		for otherKey, otherValue := range s.choices {
			if otherKey == key || !strings.HasPrefix(otherKey, JDKConditionPrefix) {
				continue
			}
			other := strings.TrimPrefix(otherKey, JDKConditionPrefix)
			if strings.ContainsAny(other+expression, "[](),!${}") {
				continue
			}
			if chosen && otherValue && !strings.HasPrefix(other, expression) && !strings.HasPrefix(expression, other) {
				return false
			}
			if chosen && !otherValue && strings.HasPrefix(expression, other) {
				return false
			}
			if !chosen && otherValue && strings.HasPrefix(other, expression) {
				return false
			}
		}
	}
	for choiceKey, value := range s.choices {
		if !strings.HasPrefix(choiceKey, JDKConditionPrefix) {
			continue
		}
		possible, certain := s.target.Match(strings.TrimPrefix(choiceKey, JDKConditionPrefix))
		if value && !possible || !value && certain {
			return false
		}
	}
	return true
}

var jdkRangeParts = regexp.MustCompile(`[\[(][^\[\]()]*[\])]`)

func (s *Scenario) excludeRange(expression string) bool {
	parts := jdkRangeParts.FindAllString(expression, -1)
	if len(parts) == 0 || strings.Join(parts, ",") != expression {
		return true
	}
	for _, part := range parts {
		bounds := strings.Split(part[1:len(part)-1], ",")
		var inverse []string
		if len(bounds) == 1 {
			inverse = []string{"(," + bounds[0] + ")", "(" + bounds[0] + ",)"}
		} else if len(bounds) == 2 {
			if bounds[0] != "" {
				end := "]"
				if part[0] == '[' {
					end = ")"
				}
				inverse = append(inverse, "(,"+bounds[0]+end)
			}
			if bounds[1] != "" {
				start := "["
				if part[len(part)-1] == ']' {
					start = "("
				}
				inverse = append(inverse, start+bounds[1]+",)")
			}
		}
		if len(inverse) == 0 {
			return false
		}
		constraint, err := targetRange(strings.Join(inverse, ","))
		if err != nil {
			return true
		}
		x := s.target.set.intersection(constraint.set)
		if x.Empty() {
			return false
		}
		s.target.set = x
	}
	return true
}

// Targets validates the public version list or creates the production fallback.
func Targets(versions, policy string) ([]JDKTarget, error) {
	if policy != "" && policy != inventory.MavenJDKFallback {
		return nil, fmt.Errorf("unsupported Maven JDK policy: %s", policy)
	}
	normalized, err := NormalizeJDKs(versions)
	if err != nil {
		return nil, err
	}
	if normalized == "" {
		return []JDKTarget{ProductionJDKs()}, nil
	}
	var targets []JDKTarget
	for _, version := range strings.Split(normalized, ",") {
		t, err := TargetJDK(version)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", version, err)
		}
		targets = append(targets, t)
	}
	return targets, nil
}
