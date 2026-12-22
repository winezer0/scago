package mavenversion

import (
	"strings"

	"deps.dev/util/semver"
	"github.com/winezer0/scago/versionaudit"
)

// Constraints holds native Maven hard requirements. It does not apply the
// minimum-candidate audit policy or interpret interval bounds as Gradle selectors.
type Constraints struct {
	constraints []*semver.Constraint
	Pin         string
}

// ParseConstraints parses literal Maven intervals and strict single pins.
// Ordinary versions remain preferences, not hard constraints.
func ParseConstraints(requirements []string) (Constraints, error) {
	var result Constraints
	for _, raw := range requirements {
		if !IsHardRequirement(raw) {
			continue
		}
		constraint, err := semver.Maven.ParseConstraint(raw)
		if err != nil {
			return result, err
		}
		result.constraints = append(result.constraints, constraint)
		value := strings.TrimSuffix(strings.TrimPrefix(raw, "["), "]")
		if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") && !strings.ContainsAny(value, "[],()") {
			result.Pin = value
		}
	}
	return result, nil
}

// IsHardRequirement distinguishes ranges/pins from ordinary preferences.
func IsHardRequirement(raw string) bool {
	raw = strings.TrimSpace(raw)
	return strings.HasPrefix(raw, "[") || strings.HasPrefix(raw, "(")
}

// Matches checks a concrete version against all hard requirements.
func (m Constraints) Matches(raw string) bool {
	if !versionaudit.IsConcreteVersion("maven", raw) || strings.ContainsAny(raw, "/\\:$") {
		return false
	}
	version, err := semver.Maven.Parse(raw)
	if err != nil {
		return false
	}
	for _, constraint := range m.constraints {
		if !constraint.MatchVersion(version) {
			return false
		}
	}
	return true
}

// Preferred returns the first ordinary version satisfying the hard constraints.
// The caller supplies nearest/first order from its own dependency traversal.
func (m Constraints) Preferred(requirements []string) string {
	for _, raw := range requirements {
		if !IsHardRequirement(raw) && m.Matches(raw) {
			return raw
		}
	}
	return ""
}
