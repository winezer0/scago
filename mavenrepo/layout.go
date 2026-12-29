package mavenrepo

import (
	"errors"
	"strings"
)

// LayoutDefault identifies Maven's standard group/artifact/version path layout.
const LayoutDefault = "default"

const defaultMirrorLayouts = "default,legacy"

// ErrUnsupportedLayout means the selected repository requires a path layout
// unavailable to the static reader. The error never contains repository secrets.
var ErrUnsupportedLayout = errors.New("Maven repository layout is not supported by static resolution")

// ValidateLayout reports whether static metadata paths can be used for this
// repository. An omitted layout means default. Mirror selection must precede
// this check because a mirror can change an unsupported layout to default.
func (repository Repository) ValidateLayout() error {
	if repository.effectiveLayout() != LayoutDefault {
		return ErrUnsupportedLayout
	}
	return nil
}

func (repository Repository) effectiveLayout() string {
	if repository.Layout == "" {
		return LayoutDefault
	}
	return repository.Layout
}

func mirrorLayoutMatches(mirror Mirror, repository Repository) bool {
	return mirror.MirrorOfLayouts == "" || mirrorPatternMatches(mirror.MirrorOfLayouts, repository.effectiveLayout(), nil)
}

// Both ID and layout patterns stop at the first explicit match or exclusion.
// Wildcards remain provisional so a later explicit exclusion can override them.
func mirrorPatternMatches(pattern, value string, special func(string) bool) bool {
	matched := false
	for _, token := range strings.Split(pattern, ",") {
		if value != "" && token == "!"+value {
			return false
		}
		if value != "" && token == value {
			return true
		}
		matched = matched || token == "*" || special != nil && special(token)
	}
	return matched
}
