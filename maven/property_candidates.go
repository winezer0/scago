package maven

import (
	"slices"
	"strings"
)

// propertyCandidates is a read-only overapproximation, never a resolver or a
// scenario cache. Exhausting the existing interpolation bounds returns unknown
// and cannot establish that a conditional identity is irrelevant.
type propertyCandidates struct {
	model     *effectiveModel
	visiting  map[string]bool
	remaining int
	bytes     int
}

func (m *effectiveModel) valuesCouldOverlap(left, right string) bool {
	state := propertyCandidates{model: m, visiting: map[string]bool{}, remaining: maxPropertySubstitutions, bytes: maxPropertyBytes}
	a, knownA := state.expand(left)
	b, knownB := state.expand(right)
	if !knownA || !knownB {
		return true
	}
	for _, value := range a {
		for _, other := range b {
			if strings.TrimSpace(value) == strings.TrimSpace(other) {
				return true
			}
		}
	}
	return false
}

func (s *propertyCandidates) expand(value string) ([]string, bool) {
	if len(value) > maxPropertyBytes || s.remaining <= 0 {
		return nil, false
	}
	span := propertyPattern.FindStringIndex(value)
	if span == nil {
		return []string{value}, true
	}
	key := value[span[0]+2 : span[1]-1]
	if s.visiting[key] || len(s.visiting) >= maxPropertyDepth {
		return nil, false
	}
	s.remaining--
	s.visiting[key] = true
	property := s.model.properties[key]
	if property == nil {
		property = s.model.systemProperties[key]
	}
	values, known := s.property(property)
	if !known || len(values) == 0 {
		delete(s.visiting, key)
		return nil, false
	}
	var expanded []string
	for _, property := range values {
		parts, ok := s.expand(property)
		if !ok {
			delete(s.visiting, key)
			return nil, false
		}
		expanded = append(expanded, parts...)
	}
	delete(s.visiting, key)
	return s.substitute(value, span, expanded)
}

func (s *propertyCandidates) substitute(value string, span []int, values []string) ([]string, bool) {
	var result []string
	for _, replacement := range values {
		candidate := value[:span[0]] + replacement + value[span[1]:]
		s.remaining--
		s.bytes -= len(candidate)
		if s.remaining <= 0 || s.bytes < 0 {
			return nil, false
		}
		expanded, known := s.expand(candidate)
		if !known {
			return nil, false
		}
		for _, item := range expanded {
			if !slices.Contains(result, item) {
				result = append(result, item)
			}
		}
	}
	return result, true
}

func (s *propertyCandidates) property(property *modelProperty) ([]string, bool) {
	if property == nil || s.remaining <= 0 {
		return nil, false
	}
	s.remaining--
	if property.evaluate != nil {
		return nil, false
	}
	if property.conditional == nil {
		return []string{property.value}, true
	}
	var values []string
	for gate := property.conditional; gate != nil; gate = gate.Earlier {
		active, known := profileGateState(gate)
		if active {
			current, ok := s.property(gate.Value)
			if !ok {
				return nil, false
			}
			values = append(values, current...)
			if known {
				return values, true
			}
		}
		if gate.Earlier == nil {
			fallback, ok := s.property(gate.Fallback)
			return append(values, fallback...), ok
		}
	}
	return values, true
}
