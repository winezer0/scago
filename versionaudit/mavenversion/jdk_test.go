package mavenversion

import (
	"strings"
	"testing"
)

func TestJDKActivationKnownAndUnknown(t *testing.T) {
	for _, test := range []struct {
		spec, version string
		match, known  bool
	}{
		{"1.8", "1.8.0_402", true, true},
		// A Java release label is not the raw java.version used by Maven.
		{"8", "1.8.0_402", false, true},
		{"[7,)", "1.7.0_80", false, true},
		{"[7,)", "1.8.0_402", false, true},
		{"[7,)", "9.0.4", true, true},
		{"[1.7,)", "1.7.0_80", true, true},
		{"[1.7,)", "17.0.2", true, true},
		{"1.4", "1.8.0_402", false, true},
		{"1.4", "17.0.2", false, true},
		{"!1.8", "17.0.2", true, true},
		{"zulu64", "zulu64-17", true, true},
		{"[17,22)", "17.0.2", true, true},
		{"[17,22)", "22", false, true},
		{"(,11),[17,22)", "17", true, true},
		{"(,11),[17,22)", "15", false, true},
		{"[1.8,1.9)", "1.8.0_402", true, true},
		{"[17", "17", false, false},
		{"![17", "17", true, false},
		{"[17,22)", "unrecognized-java", false, false},
		{"${jdk.range}", "17", false, false},
		{"[22,17)", "17", false, false},
		{"[garbage,22)", "17", false, false},
		{strings.Repeat("!", 10001) + "[17", "17", true, false},
	} {
		t.Run(test.spec+"/"+test.version, func(t *testing.T) {
			match, known := MatchJDK(test.spec, test.version)
			if match != test.match || known != test.known {
				t.Fatalf("got (%t,%t), want (%t,%t)", match, known, test.match, test.known)
			}
		})
	}
}
