package mavenversion

import (
	"encoding/json"
	"strings"

	"github.com/winezer0/scago/inventory"
)

const (
	activationJDK              = "jdk"
	activationProperty         = "property"
	activationPropertyPresence = "property-presence"
	activationFile             = "file"
	activationKeyPrefix        = "target="
	activationOSPrefix         = "os."
	activationRegexPrefix      = "regex:"
	// OSName, OSFamily, OSArch and OSVersion identify Maven OS activation fields.
	OSName    = "name"
	OSFamily  = "family"
	OSArch    = "arch"
	OSVersion = "version"
)

// ActivationCondition identifies a target fact, not a profile or a scan host.
// The same fact is shared across POMs; relative file facts retain their owner.
type ActivationCondition struct {
	kind, scope, name, value string
	negative                 bool
}

func JDKActivation(expression string) ActivationCondition {
	expression = strings.TrimSpace(expression)
	c := ActivationCondition{kind: activationJDK}
	for strings.HasPrefix(expression, "!") {
		c.negative = !c.negative
		expression = strings.TrimPrefix(expression, "!")
	}
	c.value = expression
	return c
}

func OSActivation(field, expression string) ActivationCondition {
	c := ActivationCondition{kind: activationOSPrefix + field, value: expression}
	if strings.HasPrefix(c.value, "!") {
		c.negative = true
		c.value = strings.TrimPrefix(c.value, "!")
	}
	if !strings.HasPrefix(c.value, activationRegexPrefix) {
		c.value = strings.ToLower(c.value)
	}
	return c
}

func PropertyActivation(name, value string) ActivationCondition {
	c := ActivationCondition{kind: activationProperty, name: strings.TrimPrefix(name, "!")}
	if strings.HasPrefix(name, "!") || value == "" {
		c.kind = activationPropertyPresence
		c.negative = strings.HasPrefix(name, "!")
	} else {
		c.value = strings.TrimPrefix(value, "!")
		c.negative = strings.HasPrefix(value, "!")
	}
	return c
}

func FileActivation(owner, path string, missing bool) ActivationCondition {
	return ActivationCondition{kind: activationFile, scope: owner, name: path, negative: missing}
}

func (c ActivationCondition) key() string {
	if c.kind == activationJDK {
		return JDKConditionPrefix + c.value
	}
	encoded, _ := json.Marshal([4]string{c.kind, c.scope, c.name, c.value})
	return activationKeyPrefix + string(encoded)
}

func decodeActivation(key string) (ActivationCondition, bool) {
	var parts [4]string
	if !strings.HasPrefix(key, activationKeyPrefix) || json.Unmarshal([]byte(strings.TrimPrefix(key, activationKeyPrefix)), &parts) != nil {
		return ActivationCondition{}, false
	}
	return ActivationCondition{kind: parts[0], scope: parts[1], name: parts[2], value: parts[3]}, true
}

// EvaluateActivation checks a conjunction without requesting a new scenario.
// An unknown conjunction is possible, but never reported as certain.
func (s *Scenario) EvaluateActivation(conditions ...ActivationCondition) (possible, certain bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.evaluateActivation(conditions)
}

func (s *Scenario) evaluateActivation(conditions []ActivationCondition) (bool, bool) {
	certain := true
	polarities := make(map[string]bool, len(conditions))
	for _, condition := range conditions {
		key := condition.key()
		if negative, exists := polarities[key]; exists && negative != condition.negative {
			return false, true
		}
		polarities[key] = condition.negative
		possible, known := s.evaluateCondition(condition)
		if !possible && known {
			return false, true
		}
		certain = certain && known
	}
	return true, certain
}

// Activate splits only a relevant, still possible conjunction. In particular,
// a known false condition vetoes unknown conditions before any branch is made.
func (s *Scenario) Activate(conditions ...ActivationCondition) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	possible, certain := s.evaluateActivation(conditions)
	if !possible || certain {
		return possible
	}
	for _, condition := range conditions {
		if _, known := s.evaluateCondition(condition); !known {
			key := condition.key()
			s.requestCondition(key)
			break
		}
	}
	return false // An incomplete draft must not be published.
}

func (s *Scenario) evaluateCondition(c ActivationCondition) (bool, bool) {
	if value, known := matchOSCondition(s.os, c); known {
		return value != c.negative, true
	}
	if value, ok := s.choices[c.key()]; ok {
		return value != c.negative, true
	}
	if c.kind == activationJDK {
		possible, certain := s.target.Match(c.value)
		if !possible {
			return c.negative, true
		}
		if certain {
			return !c.negative, true
		}
	} else if value, known := s.inferActivation(c); known {
		return value != c.negative, true
	}
	return true, false
}

// inferActivation uses only implications that hold for a single target. OS
// families may overlap (for example mac and unix), so arbitrary family pairs
// are deliberately not considered exclusive.
func (s *Scenario) inferActivation(c ActivationCondition) (bool, bool) {
	for key, value := range s.choices {
		other, ok := decodeActivation(key)
		if !ok || key == c.key() {
			continue
		}
		if c.name == other.name && c.scope == other.scope {
			if c.kind == activationProperty && other.kind == activationPropertyPresence && !value {
				return false, true
			}
			if c.kind == activationPropertyPresence && other.kind == activationProperty && value {
				return true, true
			}
			if c.kind == activationProperty && other.kind == c.kind && value && c.value != other.value {
				return false, true
			}
		}
		if value && other.kind == activationOSPrefix+OSName && !strings.HasPrefix(other.value, activationRegexPrefix) {
			if matched, known := matchOSCondition(inventory.MavenOS{Name: other.value}, c); known {
				return matched, true
			}
		}
		if !value || c.kind != other.kind || c.value == other.value {
			continue
		}
		switch c.kind {
		case activationOSPrefix + OSName, activationOSPrefix + OSArch, activationOSPrefix + OSVersion:
			if !strings.HasPrefix(c.value, activationRegexPrefix) && !strings.HasPrefix(other.value, activationRegexPrefix) {
				return false, true
			}
		case activationOSPrefix + OSFamily:
			if disjointOSFamilies(c.value, other.value) {
				return false, true
			}
		}
	}
	return false, false
}

func disjointOSFamilies(a, b string) bool {
	// Restrict this table to well-established disjoint families. In particular,
	// win9x/windows and mac/unix must be allowed together.
	if a == "winnt" && b == "win9x" || a == "win9x" && b == "winnt" {
		return true
	}
	if a == "windows" || a == "win9x" || a == "winnt" {
		return b == "unix" || b == "mac"
	}
	if b == "windows" || b == "win9x" || b == "winnt" {
		return a == "unix" || a == "mac"
	}
	return false
}

func (s *Scenario) consistentActivations() bool {
	for key, value := range s.choices {
		if c, ok := decodeActivation(key); ok {
			if inferred, known := s.inferActivation(c); known && inferred != value {
				return false
			}
		}
	}
	return true
}
