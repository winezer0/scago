package inventory

import "testing"

func TestMavenEnvironmentSnapshotAndEquality(t *testing.T) {
	input := MavenEnvironment{JDK: "25", Profiles: []string{"production", "!test"}, Properties: map[string]string{"revision": "1"}}
	snapshot := input.Clone()
	input.Profiles[0], input.Properties["revision"] = "other", "2"
	if snapshot.Profiles[0] != "production" || snapshot.Properties["revision"] != "1" || snapshot.Equal(input) {
		t.Fatalf("target configuration was not frozen: %+v", snapshot)
	}
	if !(MavenEnvironment{}).Equal(MavenEnvironment{Profiles: []string{}, Properties: map[string]string{}}) {
		t.Fatal("JSON omitted empty collections must compare equally")
	}
}
