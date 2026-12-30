package mavenlaunch

import (
	"runtime"
	"testing"
)

func TestEnvironmentSnapshotAndExplicitOverrides(t *testing.T) {
	t.Setenv("SCAGO_ENVIRONMENT_TEST", "inherited")
	overrides := map[string]string{"SCAGO_ENVIRONMENT_TEST": "explicit"}
	actual, err := Environment(overrides)
	if err != nil || actual["SCAGO_ENVIRONMENT_TEST"] != "explicit" {
		t.Fatalf("override failed: %v", err)
	}
	actual["SCAGO_ENVIRONMENT_TEST"] = "changed"
	if overrides["SCAGO_ENVIRONMENT_TEST"] != "explicit" {
		t.Fatal("caller overrides mutated")
	}
	for _, invalid := range []map[string]string{{"bad=key": "x"}, {"": "x"}, {"key": "x\x00"}} {
		if _, err := Environment(invalid); err == nil {
			t.Fatal("invalid environment accepted")
		}
	}
	if runtime.GOOS == "windows" {
		if _, err := Environment(map[string]string{"Path": "one", "PATH": "two"}); err == nil {
			t.Fatal("ambiguous Windows overrides accepted")
		}
	}
}
