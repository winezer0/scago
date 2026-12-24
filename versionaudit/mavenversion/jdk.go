package mavenversion

import (
	"regexp"
	"strings"

	"deps.dev/util/semver"
)

var numericJDKVersion = regexp.MustCompile(`^[0-9]+(?:[._][0-9]+)*(?:[-+][a-zA-Z0-9][a-zA-Z0-9._+\-]*)?$`)

// MatchJDK distinguishes a known mismatch from an expression we cannot judge.
// Negating an unknown result must not turn conservative inclusion into exclusion.
func MatchJDK(spec, version string) (match, known bool) {
	spec, version = strings.TrimSpace(spec), strings.TrimSpace(version)
	negative := false
	for strings.HasPrefix(spec, "!") {
		negative = !negative
		spec = spec[1:]
	}
	defer func() {
		if negative {
			match = !match
		}
	}()
	if spec == "" || version == "" || strings.ContainsAny(spec, "${} \t\r\n") {
		return false, false
	}
	if !strings.ContainsAny(spec, "[](),") {
		return strings.HasPrefix(version, spec), true
	}
	if !numericJDKVersion.MatchString(version) {
		return false, false
	}
	if !supportedJDKRange(spec) {
		return false, false
	}
	constraint, err := parseJDKSet(spec)
	if err != nil {
		return false, false
	}
	parsed, err := semver.Maven.Parse(version)
	if err != nil {
		return false, false
	}
	return constraint.matches(parsed), true
}

func supportedJDKRange(spec string) bool {
	if strings.ContainsAny(spec, "${} \t\r\n") {
		return false
	}
	bounds := strings.FieldsFunc(spec, func(r rune) bool { return strings.ContainsRune("[](),", r) })
	if len(bounds) == 0 {
		return false
	}
	for _, bound := range bounds {
		if !numericJDKVersion.MatchString(strings.TrimSpace(bound)) {
			return false
		}
	}
	return true
}
