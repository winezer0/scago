package mavenversion

import (
	"context"
	"regexp"
	"strings"

	"github.com/winezer0/scago/inventory"
)

type targetOSKey struct{}

// WithTargetOS freezes explicit platform facts without inspecting the scan host.
func WithTargetOS(ctx context.Context, target inventory.MavenOS) context.Context {
	return context.WithValue(ctx, targetOSKey{}, target)
}

// MatchOS evaluates one Maven OS activation against explicitly supplied facts.
// Unsupported families stay unknown rather than being treated as false.
func MatchOS(target inventory.MavenOS, field, expression string) (bool, bool) {
	c := OSActivation(field, expression)
	value, known := matchOSCondition(target, c)
	return value != c.negative, known
}

func matchOSCondition(target inventory.MavenOS, c ActivationCondition) (bool, bool) {
	var value string
	switch c.kind {
	case activationOSPrefix + OSName:
		value = target.Name
	case activationOSPrefix + OSArch:
		value = target.Arch
	case activationOSPrefix + OSVersion:
		value = target.Version
	case activationOSPrefix + OSFamily:
		return matchOSFamily(target.Name, c.value)
	default:
		return false, false
	}
	if value == "" {
		return false, false
	}
	if c.kind == activationOSPrefix+OSVersion && strings.HasPrefix(c.value, activationRegexPrefix) {
		pattern, err := regexp.Compile("^(?:" + strings.TrimPrefix(c.value, activationRegexPrefix) + ")$")
		if err != nil {
			return false, false
		}
		return pattern.MatchString(strings.ToLower(value)), true
	}
	return strings.EqualFold(value, c.value), true
}

func matchOSFamily(name, family string) (bool, bool) {
	if name == "" {
		return false, false
	}
	name = strings.ToLower(name)
	windows := strings.Contains(name, "windows")
	mac := strings.Contains(name, "mac")
	unix := strings.Contains(name, "linux") || strings.Contains(name, "bsd") || strings.Contains(name, "sunos") || strings.Contains(name, "solaris") || strings.Contains(name, "aix") || strings.Contains(name, "hp-ux") || mac && strings.HasSuffix(name, "x")
	switch family {
	case "windows":
		return windows, true
	case "win9x":
		return name == "windows 95" || name == "windows 98" || name == "windows me" || name == "windows ce", true
	case "dos":
		return windows || strings.Contains(name, "dos"), true
	case "mac":
		return mac, true
	case "unix":
		return unix, true
	case "os/2", "netware", "openvms", "tandem", "z/os", "os/400":
		return strings.Contains(name, family), true
	}
	return false, false
}
