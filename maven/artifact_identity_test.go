package maven

import "testing"

func TestArtifactPURLUsesResolvedExtensionIdentity(t *testing.T) {
	for _, test := range []struct {
		name     string
		artifact Artifact
		want     string
	}{
		{"jar", Artifact{Group: "g", Name: "a", Version: "1", Type: "jar"}, "pkg:maven/g/a@1"},
		{"classifier", Artifact{Group: "g", Name: "a", Version: "1", Type: "jar", Classifier: "tests"}, "pkg:maven/g/a@1?classifier=tests"},
		{"pom", Artifact{Group: "g", Name: "a", Version: "1", Type: "pom"}, "pkg:maven/g/a@1?type=pom"},
		{"unknown version", Artifact{Group: "g", Name: "a", Type: "jar"}, "pkg:maven/g/a"},
		{"unknown group", Artifact{Group: "${g}", Name: "a", Version: "1"}, ""},
		{"missing name", Artifact{Group: "g", Version: "1"}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.artifact.PURL(); got != test.want {
				t.Fatalf("PURL=%s want=%s", got, test.want)
			}
		})
	}
}
