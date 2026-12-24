package mavenversion

import (
	"testing"

	"deps.dev/util/semver"
)

func TestJDKSetIntersectionEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name, left, right string
		empty             bool
	}{
		{"legacy gap", productionJDKRange, "[1.9,9)", true},
		{"modern gap", productionJDKRange, "[7,9)", true},
		{"legacy eight", productionJDKRange, "[1.8,1.9)", false},
		{"open left", "[9,10)", "[10,11)", true},
		{"open right", "[9,10]", "(10,11)", true},
		{"closed point", "[9,10]", "[10,11)", false},
		{"singleton", "[9]", "[9,10)", false},
		{"legacy patch", "[1.8,1.9)", "[1.8.0_402]", false},
		{"modern patch", "[17,18)", "[17.0.12]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left := mustJDKSet(t, tc.left)
			right := mustJDKSet(t, tc.right)
			beforeLeft, beforeRight := left.String(), right.String()
			result := left.intersection(right)
			if result.Empty() != tc.empty || !result.equal(right.intersection(left)) {
				t.Fatalf("intersection=%s empty=%t, want empty=%t and commutative", result, result.Empty(), tc.empty)
			}
			if left.String() != beforeLeft || right.String() != beforeRight {
				t.Fatal("intersection mutated an input")
			}
		})
	}
}

func TestJDKSetUnionAndMembership(t *testing.T) {
	left, right := mustJDKSet(t, "[9,10)"), mustJDKSet(t, "[10,11)")
	if result := left.union(right); !result.equal(mustJDKSet(t, "[9,11)")) {
		t.Fatalf("touching union=%s", result)
	}
	gap := mustJDKSet(t, "[9,10)").union(mustJDKSet(t, "(10,11)"))
	if len(gap) != 2 {
		t.Fatalf("open gap merged: %s", gap)
	}
	for _, tc := range []struct {
		version string
		want    bool
	}{{"9", true}, {"10", false}, {"10.1", true}, {"11", false}} {
		v, err := semver.Maven.Parse(tc.version)
		if err != nil {
			t.Fatal(err)
		}
		if got := gap.matches(v); got != tc.want {
			t.Errorf("membership(%s)=%t", tc.version, got)
		}
	}
	if left.String() != mustJDKSet(t, "[9,10)").String() || right.String() != mustJDKSet(t, "[10,11)").String() {
		t.Fatal("union mutated an input")
	}
	if !mustJDKSet(t, "[9,)").unbounded() || left.unbounded() {
		t.Fatal("incorrect unbounded result")
	}
	if _, err := parseJDKSet("[9,10)garbage"); err == nil {
		t.Fatal("invalid range accepted")
	}
}

func mustJDKSet(t *testing.T, expression string) jdkSet {
	t.Helper()
	set, err := parseJDKSet(expression)
	if err != nil {
		t.Fatal(err)
	}
	return set
}
