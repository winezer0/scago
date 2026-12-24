package mavenversion

// ConditionalProperty retains an immutable property override. Reading it is the
// only operation which may request a target branch. Earlier preserves the
// declaration order of multiple overrides. Conditions and values belong to one
// Scenario and must not be reused by another scenario or scan.
type ConditionalProperty[T any] struct {
	Scenario   *Scenario
	Conditions []ActivationCondition
	Value      T
	Fallback   T
	Earlier    *ConditionalProperty[T]
	Unless     [][]ActivationCondition
}

// Read selects the property using the native scenario, including its fallback.
// An unresolved predicate requests a replay before this draft can be published.
func (p *ConditionalProperty[T]) Read() T {
	possible, certain := p.Scenario.EvaluateActivation(p.Conditions...)
	if possible {
		allowed, known := p.Scenario.noneActive(p.Unless)
		if !known {
			return p.Value
		}
		if allowed {
			if !certain {
				p.Scenario.Activate(p.Conditions...)
			}
			// An unresolved choice returns a provisional value, without reading earlier
			// overrides. Explore discards this draft before publishing and replays it.
			return p.Value
		}
	}
	if p.Earlier != nil {
		return p.Earlier.Read()
	}
	return p.Fallback
}

// noneActive evaluates default-profile suppression only when its value is read.
func (s *Scenario) noneActive(groups [][]ActivationCondition) (bool, bool) {
	for _, group := range groups {
		if possible, certain := s.EvaluateActivation(group...); possible && certain {
			return false, true
		}
	}
	for _, group := range groups {
		if possible, certain := s.EvaluateActivation(group...); possible && !certain {
			s.Activate(group...)
			return false, false
		}
	}
	return true, true
}
