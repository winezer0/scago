package inventory

import "testing"

func TestActivationStatus(t *testing.T) {
	for _, tc := range []struct {
		name         string
		declarations []Declaration
		want         string
	}{
		{"unknown", nil, ActivationUnknown},
		{"conditional", []Declaration{{Conditions: []string{"jdk=17"}}}, ActivationConditional},
		{"unconditional path wins", []Declaration{{Conditions: []string{"jdk=17"}}, {}}, ActivationConfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ActivationStatus(tc.declarations); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}
