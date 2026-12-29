package inventory

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMavenExplorationLimits(t *testing.T) {
	for _, test := range []struct {
		name    string
		input   MavenExplorationLimits
		want    MavenExplorationLimits
		invalid bool
	}{
		{"defaults", MavenExplorationLimits{}, MavenExplorationLimits{128, 16}, false},
		{"explicit", MavenExplorationLimits{512, 64}, MavenExplorationLimits{512, 64}, false},
		{"independent limits", MavenExplorationLimits{1, 64}, MavenExplorationLimits{1, 64}, false},
		{"negative attempts", MavenExplorationLimits{-1, 4}, MavenExplorationLimits{-1, 4}, true},
		{"negative completed", MavenExplorationLimits{4, -1}, MavenExplorationLimits{4, -1}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := test.input.Defaults()
			if got != test.want || (got.Validate() != nil) != test.invalid {
				t.Fatalf("limits=%+v err=%v", got, got.Validate())
			}
		})
	}
	if (MavenExplorationLimits{}).Validate() == nil {
		t.Fatal("persisted effective limits cannot be absent")
	}
}

func TestPersistedMavenExplorationLimitsAreRequired(t *testing.T) {
	for _, test := range []struct {
		name   string
		limits string
		valid  bool
	}{
		{"effective", `"exploration":{"max_attempts":128,"max_completed":16}`, true},
		{"absent", `"workspace":false`, false},
		{"null", `"exploration":null`, false},
		{"empty", `"exploration":{}`, false},
		{"zero attempts", `"exploration":{"max_attempts":0,"max_completed":16}`, false},
		{"negative completed", `"exploration":{"max_attempts":128,"max_completed":-1}`, false},
		{"unsupported field", `"exploration":{"max_attempts":128,"max_completed":16,"unlimited":true}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := `{"policy":"test","fingerprint":"` + strings.Repeat("a", 64) + `","source_path":"pom.xml","maven":{"metadata_limits":{"max_read_bytes":1024,"max_retained_bytes":512},` + test.limits + `}}`
			var context ResolutionContext
			err := json.Unmarshal([]byte(data), &context)
			if (err == nil) != test.valid {
				t.Fatalf("err=%v context=%+v", err, context)
			}
		})
	}
}

func TestMavenMetadataLimits(t *testing.T) {
	for _, test := range []struct {
		input   MavenMetadataLimits
		invalid bool
	}{
		{MavenMetadataLimits{}, false},
		{MavenMetadataLimits{1, 1}, false},
		{MavenMetadataLimits{-1, 1}, true},
		{MavenMetadataLimits{1, -1}, true},
	} {
		effective := test.input.Defaults()
		if (effective.Validate() != nil) != test.invalid {
			t.Fatalf("limits=%+v err=%v", effective, effective.Validate())
		}
	}
	if (MavenMetadataLimits{}).Defaults() != (MavenMetadataLimits{DefaultMavenReadBytes, DefaultMavenRetainedBytes}) {
		t.Fatal("metadata defaults changed")
	}
	if (MavenMetadataLimits{}).Validate() == nil {
		t.Fatal("missing persisted metadata limits accepted")
	}
	data := `{"policy":"test","fingerprint":"` + strings.Repeat("a", 64) + `","maven":{"exploration":{"max_attempts":128,"max_completed":16}}}`
	var context ResolutionContext
	if json.Unmarshal([]byte(data), &context) == nil {
		t.Fatal("earlier 1.4 draft without metadata limits accepted")
	}
}
