package mavenversion

import (
	"context"
	"github.com/winezer0/scago/inventory"
	"testing"
)

func TestExplicitTargetOS(t *testing.T) {
	windows := inventory.MavenOS{Name: "Windows 11", Arch: "amd64", Version: "10.0"}
	for _, tc := range []struct {
		field, expr string
		want, known bool
	}{
		{OSName, "windows 11", true, true}, {OSName, "linux", false, true},
		{OSFamily, "windows", true, true}, {OSFamily, "unix", false, true},
		{OSFamily, "mac", false, true}, {OSArch, "amd64", true, true},
		{OSArch, "!aarch64", true, true}, {OSVersion, "regex:10.*", true, true},
	} {
		t.Run(tc.field+tc.expr, func(t *testing.T) {
			got, known := MatchOS(windows, tc.field, tc.expr)
			if got != tc.want || known != tc.known {
				t.Fatalf("got %v/%v", got, known)
			}
		})
	}
	if _, known := MatchOS(inventory.MavenOS{}, OSFamily, "windows"); known {
		t.Fatal("unknown host inferred")
	}
	targets, _ := Targets("21", "")
	values, _, err := Explore(WithTargetOS(context.Background(), windows), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) (bool, error) {
		return ScenarioFrom(ctx).Activate(OSActivation(OSFamily, "windows"), OSActivation(OSArch, "amd64")), nil
	})
	if err != nil || len(values) != 1 || !values[0] {
		t.Fatalf("values=%v err=%v", values, err)
	}
}

func TestOSFamilies(t *testing.T) {
	for _, tc := range []struct {
		name, family string
		want         bool
	}{
		{"Linux", "unix", true}, {"Mac OS X", "unix", true}, {"Mac OS X", "mac", true},
		{"Windows 11", "win9x", false}, {"Windows 98", "win9x", true},
		{"Linux", "linux", true}, {"Linux", "!linux", false},
		{"Linux", "solaris", false}, {"Linux", "!solaris", true},
		{"SunOS Solaris", "solaris", true}, {"FreeBSD", "bsd", true},
		{"Windows 11", "linux", false}, {"CustomOS", "CUSTOM", true},
		{"Windows 11", "winnt", true}, {"Windows 98 SE", "winnt", false},
		{"Windows 98 SE", "win9x", true}, {"Linux", "winnt", false},
	} {
		got, known := MatchOS(inventory.MavenOS{Name: tc.name}, OSFamily, tc.family)
		if !known || got != tc.want {
			t.Fatalf("%+v got %v/%v", tc, got, known)
		}
	}
}

func TestUnknownWindowsFamiliesRemainMutuallyExclusive(t *testing.T) {
	targets, err := Targets("17", "")
	if err != nil {
		t.Fatal(err)
	}
	values, _, err := Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) ([2]bool, error) {
		scenario := ScenarioFrom(ctx)
		nt := scenario.Activate(OSActivation(OSFamily, "winnt"))
		legacy := scenario.Activate(OSActivation(OSFamily, "win9x"))
		return [2]bool{nt, legacy}, nil
	})
	if err != nil || len(values) != 3 {
		t.Fatalf("unknown platform hypotheses=%v error=%v", values, err)
	}
	for _, value := range values {
		if value[0] && value[1] {
			t.Fatal("mutually exclusive Windows families were activated together")
		}
	}
}
