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
// Missing target facts stay unknown. Non-special family names use Maven's
// case-insensitive os.name substring rule rather than inventing a platform family.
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
	win9x := windows && (strings.Contains(name, "95") || strings.Contains(name, "98") || strings.Contains(name, "me") || strings.Contains(name, "ce"))
	mac := strings.Contains(name, "mac")
	unix := strings.Contains(name, "linux") || strings.Contains(name, "bsd") || strings.Contains(name, "sunos") || strings.Contains(name, "solaris") || strings.Contains(name, "aix") || strings.Contains(name, "hp-ux") || mac && strings.HasSuffix(name, "x")
	switch family {
	case "windows":
		return windows, true
	case "win9x":
		return win9x, true
	case "winnt":
		return windows && !win9x, true
	case "dos":
		return windows || strings.Contains(name, "dos"), true
	case "mac":
		return mac, true
	case "unix":
		return unix, true
	case "os/2", "netware", "openvms", "tandem", "z/os", "os/400":
		return strings.Contains(name, family), true
	}
	return strings.Contains(name, strings.ToLower(family)), true
}
