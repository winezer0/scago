package mavenexec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/processkit/processrunner"
)

func TestExplicitJVMOptionPaths(t *testing.T) {
	java := os.Getenv("SCAGO_MAVEN_LAUNCH_JAVA")
	if java == "" {
		t.Skip("explicit real JVM is not configured")
	}
	sources, options, _ := nativeFixture(t)
	options.IsolatedEnvironment = true
	var err error
	options.Environment, err = PrepareEnvironment(EnvironmentOptions{PathDirectories: []string{filepath.Dir(java)}})
	if err != nil {
		t.Fatal(err)
	}
	value := filepath.Join(t.TempDir(), "store with spaces", "trust.jks")
	options.JVMOptions = []string{"-Xmx128m", "-Djavax.net.ssl.trustStore=" + value}
	options.Environment, _ = executionEnvironment(options)
	workspace, err := newCommandWorkspace(t.Context(), sources, options)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.close()
	invocation := workspace.invocation(options, "pom.xml")
	invocation.Binary, invocation.Args = java, []string{"-XshowSettings:properties", "-version"}
	result, err := processrunner.Run(t.Context(), invocation, processrunner.RunOptions{})
	if err != nil || !strings.Contains(string(result.Output), "javax.net.ssl.trustStore = "+value) {
		t.Fatalf("JVM option path was changed (error %v)", err)
	}
	if !strings.Contains(string(result.Output), "java.io.tmpdir = "+workspace.temporary) || !strings.Contains(string(result.Output), "user.home = "+workspace.home) {
		t.Fatal("actual JVM did not use private HOME and temporary directory")
	}
}
