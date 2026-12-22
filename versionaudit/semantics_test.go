package versionaudit

import "testing"

func TestIsConcreteVersion(t *testing.T) {
	for _, tc := range []struct {
		ecosystem, version string
		want               bool
	}{
		{"maven", "33.7.2-jre", true},
		{"maven", "10.+", false},
		{"maven", "[10.+,)", false},
		{"npm", "1.2.3", true},
		{"npm", "^1.2.3", false},
		{"pypi", "1.0rc1", true},
		{"go", "v1.2.3", true},
		{"unknown", "1.0", false},
		{"maven", "", false},
	} {
		t.Run(tc.ecosystem+"/"+tc.version, func(t *testing.T) {
			if got := IsConcreteVersion(tc.ecosystem, tc.version); got != tc.want {
				t.Fatalf("IsConcreteVersion(%q, %q) = %v, want %v", tc.ecosystem, tc.version, got, tc.want)
			}
		})
	}
}
