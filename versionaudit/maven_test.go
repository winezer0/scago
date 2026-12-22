package versionaudit

import "testing"

func TestNativeMavenConstraintsKeepLiteralBoundsAndPreferences(t *testing.T) {
	for _, tc := range []struct {
		name           string
		raw            []string
		preferred, pin string
	}{
		{"literal plus", []string{"[10.+,)", "33.7.2-jre"}, "33.7.2-jre", ""},
		{"outside", []string{"[10.+,)", "9.0"}, "", ""},
		{"strict", []string{"[2]", "1"}, "", "2"},
		{"first preference", []string{"[1,4)", "2", "3"}, "2", ""},
		{"dynamic is not concrete", []string{"[1,4)", "2.+"}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			constraints, err := ParseMavenConstraints(tc.raw)
			if err != nil || constraints.Preferred(tc.raw) != tc.preferred || constraints.Pin != tc.pin {
				t.Fatalf("constraints=%+v preferred=%q err=%v", constraints, constraints.Preferred(tc.raw), err)
			}
		})
	}
	if _, err := ParseMavenConstraints([]string{"[broken"}); err == nil {
		t.Fatal("invalid interval accepted")
	}
}
