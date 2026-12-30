//go:build !windows

package mavenlaunch

import "github.com/winezer0/processkit/processrunner"

// Invocation preserves direct execution on platforms with executable scripts.
func Invocation(invocation processrunner.Invocation) (processrunner.Invocation, error) {
	return invocation, nil
}
