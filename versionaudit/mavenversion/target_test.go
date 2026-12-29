package mavenversion

import (
	"context"
	"github.com/winezer0/scago/inventory"
	"strings"
	"testing"
)

func TestTargetJDKFamiliesAndProduction(t *testing.T) {
	for _, tc := range []struct {
		target, spec      string
		possible, certain bool
	}{
		{"", "1.4", false, false}, {"", "[1.4,1.7)", false, false},
		{"", "1.8", true, false}, {"", "17", true, false},
		{"", "1.9", false, false}, {"", "1.17", false, false},
		{"", "[7,)", true, false}, {"", "[1.7,)", true, true},
		{"", "[25,)", true, false}, {"17", "1.8", false, false},
		{"8", "1.8", true, true}, {"8", "8", false, false},
		{"17", "[11,)", true, true}, {"17", "[17.0.5,)", true, false},
		{"17.0.2", "[17.0.5,)", false, false}, {"6", "1.6", true, true},
	} {
		t.Run(tc.target+"/"+tc.spec, func(t *testing.T) {
			target := ProductionJDKs()
			if tc.target != "" {
				var err error
				target, err = TargetJDK(tc.target)
				if err != nil {
					t.Fatal(err)
				}
			}
			p, c := target.Match(tc.spec)
			if p != tc.possible || c != tc.certain {
				t.Fatalf("got %v/%v want %v/%v set=%s", p, c, tc.possible, tc.certain, target.set.String())
			}
		})
	}
}

func TestNormalizeTargetJDKs(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		bad      bool
	}{{"1.8,17,8", "17,8", false}, {"17.0.2", "17.0.2", false}, {"1.8.0_402", "1.8.0_402", false}, {">=7", "", true}, {"17,", "", true}, {"java.exe", "", true}, {"1.17", "", true}} {
		t.Run(tc.in, func(t *testing.T) {
			got, err := NormalizeJDKs(tc.in)
			if (err != nil) != tc.bad || got != tc.want {
				t.Fatalf("%q %v", got, err)
			}
		})
	}
}

func TestScenariosPreserveExclusiveVersions(t *testing.T) {
	targets, _ := Targets("", "")
	values, conditions, err := Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) (string, error) {
		s := ScenarioFrom(ctx)
		version := "base"
		if s.JDK("1.8") {
			version = "8"
		}
		if s.JDK("17") {
			version += "/17"
		}
		return version, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 3 || len(conditions) != 3 {
		t.Fatalf("%v %v", values, conditions)
	}
	for _, v := range values {
		if strings.Contains(v, "8/17") {
			t.Fatalf("impossible combination: %s", v)
		}
	}
}
