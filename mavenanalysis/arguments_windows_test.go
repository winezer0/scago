package mavenanalysis

import (
	"github.com/winezer0/processkit/processrunner"
	"golang.org/x/sys/windows"
	"testing"
)

func testArguments(t *testing.T, invocation processrunner.Invocation) []string {
	t.Helper()
	args, err := windows.DecomposeCommandLine(invocation.Environment["SCAGO_MAVEN_LAUNCH_COMMAND"])
	if err != nil || len(args) == 0 {
		t.Fatalf("launcher arguments: %v", err)
	}
	return args[1:]
}
