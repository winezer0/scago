package npmdata

import (
	"sort"
	"strings"
)

type Requirement struct {
	Name, Version, Kind       string
	Optional, OptionalUnknown bool
}

func sortedKeys[T any](values map[string]T) []string {
	out := make([]string, 0, len(values))
	for k := range values {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
func AliasTarget(value string) (string, string, bool) {
	if !strings.HasPrefix(value, "npm:") {
		return "", value, false
	}
	value = strings.TrimPrefix(value, "npm:")
	index := strings.LastIndex(value, "@")
	if index > 0 {
		return value[:index], value[index+1:], true
	}
	return value, "*", true
}

func Declarations(m Manifest, importer bool) []Requirement {
	var out []Requirement
	groups := []struct {
		kind   string
		values map[string]string
	}{{"dependencies", m.Dependencies}, {"optionalDependencies", m.OptionalDependencies}, {"peerDependencies", m.PeerDependencies}}
	if importer {
		groups = append(groups, struct {
			kind   string
			values map[string]string
		}{"devDependencies", m.DevDependencies})
	}
	for _, group := range groups {
		for _, name := range sortedKeys(group.values) {
			optional := group.kind == "optionalDependencies" || group.kind == "peerDependencies" && m.PeerMeta[name].Optional
			out = append(out, Requirement{Name: name, Version: group.values[name], Kind: group.kind, Optional: optional, OptionalUnknown: m.Legacy})
		}
	}
	return out
}
