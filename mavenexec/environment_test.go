package mavenexec

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/winezer0/processkit/processrunner"
)

func TestExplicitRuntimeEnvironment(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	t.Setenv("SCAGO_TEST_HOST_SECRET", "must-not-inherit")
	t.Setenv("PATH", "unapproved-host-path")
	t.Setenv("MAVEN_OPTS", "-Dhost.injected=true")
	// Windows lookup must use the OS API rather than the mutable host variable.
	if runtime.GOOS == "windows" {
		t.Setenv("SYSTEMROOT", "unapproved-host-root")
	}
	options := EnvironmentOptions{PathDirectories: []string{first, second}}
	environment, err := PrepareEnvironment(options)
	if err != nil {
		t.Fatal(err)
	}
	paths := filepath.SplitList(environment["PATH"])
	if len(paths) < 2 || paths[0] != first || paths[1] != second {
		t.Fatal("approved PATH order changed")
	}
	wantNames := map[string]bool{"PATH": true}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"SYSTEMROOT", "WINDIR", "COMSPEC"} {
			wantNames[name] = true
		}
		if !filepath.IsAbs(environment["SYSTEMROOT"]) || len(paths) != 3 || filepath.Dir(environment["COMSPEC"]) != paths[2] {
			t.Fatal("OS runtime baseline missing")
		}
	} else if len(paths) != 2 {
		t.Fatal("Unix baseline added implicit PATH entries")
	}
	for name := range environment {
		if !wantNames[name] {
			t.Fatal("unexpected baseline variable:", name)
		}
	}
	if err := processrunner.ValidateEnvironment(environment, true); err != nil {
		t.Fatal(err)
	}
	environment["SCAGO_TASK"] = "changed"
	again, err := PrepareEnvironment(options)
	if err != nil || again["SCAGO_TASK"] != "" || !reflect.DeepEqual(options.PathDirectories, []string{first, second}) {
		t.Fatal("runtime environments share caller state")
	}
}

func TestRuntimeEnvironmentRejectsInvalidDirectories(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{"relative", file, file + ".missing", t.TempDir() + string(os.PathListSeparator) + t.TempDir()} {
		if _, err := PrepareEnvironment(EnvironmentOptions{PathDirectories: []string{directory}}); err == nil {
			t.Fatal("invalid PATH accepted")
		}
	}
	if _, err := PrepareEnvironment(EnvironmentOptions{SystemRoot: "relative"}); err == nil {
		t.Fatal("invalid platform SystemRoot accepted")
	}
}

func TestExplicitSystemRootTakesPrecedence(t *testing.T) {
	if runtime.GOOS != "windows" {
		return
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "System32"), 0700); err != nil {
		t.Fatal(err)
	}
	environment, err := PrepareEnvironment(EnvironmentOptions{SystemRoot: root})
	if err != nil || environment["SYSTEMROOT"] != root || environment["WINDIR"] != root || environment["PATH"] != filepath.Join(root, "System32") {
		t.Fatalf("explicit SystemRoot was not used: %v", err)
	}
}

func TestMissingRuntimeEnvironmentFailsBeforeExecution(t *testing.T) {
	if runtime.GOOS != "windows" {
		return
	}
	sources, options, runner := nativeFixture(t)
	options.IsolatedEnvironment, options.Environment = true, nil
	if err := Check(sources, options); err == nil || !strings.Contains(err.Error(), "SYSTEMROOT") {
		t.Fatalf("preflight did not explain missing SYSTEMROOT: %v", err)
	}
	if _, err := Resolve(t.Context(), sources, options); err == nil {
		t.Fatal("missing runtime environment reached execution")
	}
	if runner.calls != 0 {
		t.Fatal("runner called before runtime validation")
	}
}
