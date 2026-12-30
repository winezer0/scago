//go:build !windows

package mavenexec

import (
	"testing"

	"github.com/winezer0/processkit/processrunner"
)

func commandArguments(t *testing.T, invocation processrunner.Invocation) []string {
	t.Helper()
	return invocation.Args
}
