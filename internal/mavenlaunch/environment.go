package mavenlaunch

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/winezer0/processkit/processrunner"
)

const invalidEnvironment = "invalid Maven execution environment"

// Environment freezes inherited values using processkit's platform name
// normalization. Explicit overrides win; duplicate platform aliases are rejected.
// Windows drive-current-directory pseudo-variables are not ordinary overrides.
// Callers must keep the process environment stable while capturing it.
func Environment(overrides map[string]string) (map[string]string, error) {
	return CaptureEnvironment(overrides, true)
}

// CaptureEnvironment optionally excludes all host values. Name normalization and
// validation are identical for both policies; callers supply runtime variables.
func CaptureEnvironment(overrides map[string]string, inherit bool) (map[string]string, error) {
	var inherited, explicit []string
	if inherit {
		for _, entry := range os.Environ() {
			if !strings.HasPrefix(entry, "=") {
				inherited = append(inherited, entry)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(overrides)) {
		if name == "" || strings.ContainsAny(name, "=\x00") || strings.ContainsRune(overrides[name], 0) {
			return nil, fmt.Errorf(invalidEnvironment)
		}
		explicit = append(explicit, name+"="+overrides[name])
	}
	base, err := processrunner.ParseEnvironment(inherited)
	if err != nil {
		return nil, fmt.Errorf(invalidEnvironment)
	}
	values, err := processrunner.ParseEnvironment(explicit)
	if err != nil || len(values) != len(overrides) {
		return nil, fmt.Errorf(invalidEnvironment)
	}
	maps.Copy(base, values)
	return base, nil
}
