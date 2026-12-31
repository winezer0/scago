//go:build !windows

package mavenanalysis

import (
	"github.com/winezer0/processkit/processrunner"
	"testing"
)

func testArguments(_ *testing.T, invocation processrunner.Invocation) []string {
	return invocation.Args
}
