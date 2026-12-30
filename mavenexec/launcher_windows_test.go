package mavenexec

import (
	"testing"

	"github.com/winezer0/processkit/processrunner"
	"golang.org/x/sys/windows"
)

func commandArguments(t *testing.T, invocation processrunner.Invocation) []string {
	t.Helper()
	// Fixture arguments contain no embedded quotes. Real Java argument semantics
	// are covered by the JVM and Maven integration tests, not this Go parser.
	command := invocation.Environment["SCAGO_MAVEN_LAUNCH_COMMAND"]
	arguments, err := windows.DecomposeCommandLine(command)
	if err != nil || len(arguments) == 0 {
		t.Fatalf("invalid standard Maven invocation: %v", err)
	}
	return arguments[1:]
}
