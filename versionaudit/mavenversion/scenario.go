package mavenversion

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/winezer0/scago/inventory"
)

const (
	JDKConditionPrefix = "jdk="
	ScenarioTraceLog   = "Maven target scenario pending=%q conditions=%v"
)

type scenarioKey struct{}

// Scenario owns one satisfiable hypothesis. Engines rebuild native models per
// hypothesis so version mediation never crosses mutually exclusive profiles.
type Scenario struct {
	mu         sync.Mutex
	target     JDKTarget
	os         inventory.MavenOS
	choices    map[string]bool
	pending    string
	unresolved map[string]bool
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
	return s.Activate(JDKActivation(expression))
}

// Choose separates unresolved OS/file/property predicates without consulting
// the scanning host. Prefer Activate for canonical target conditions; opaque
// keys must retain the declaring context when that context changes the fact.
func (s *Scenario) Choose(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if choice, ok := s.choices[key]; ok {
		return choice
	}
	s.requestCondition(key)
	return false
}

// requestCondition records every predicate read by this draft. The explorer
// replays their joint assignment before accepting any native result.
func (s *Scenario) requestCondition(key string) {
	if s.unresolved == nil {
		s.unresolved = map[string]bool{}
	}
	s.unresolved[key] = true
	if s.pending == "" || key < s.pending {
		s.pending = key
	}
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

// PendingCondition identifies the unresolved predicate that will split this
// draft. An empty value means the current hypothesis completed without a split.
func (s *Scenario) PendingCondition() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pending
}

func (s *Scenario) restrict(key string, chosen bool) bool {
	if !strings.HasPrefix(key, JDKConditionPrefix) {
		return s.consistentActivations()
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
