package maven

import (
	"context"
	"strings"
	"testing"
)

func TestSnapshotSelectionBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, data, want string }{
		{"pom only", snapshotMetadata, "1.0-20261219.110000-2"},
		{"wrong coordinate", strings.Replace(snapshotMetadata, "fixture", "other", 1), ""},
		{"classified only", strings.Replace(snapshotMetadata, "<extension>pom</extension><value>", "<extension>pom</extension><classifier>sources</classifier><value>", 1), ""},
		{"invalid timestamp", strings.ReplaceAll(snapshotMetadata, "20261219.110000", "20269999.110000"), ""},
		{"trailing root", snapshotMetadata + "<metadata/>", ""},
		{"DTD", `<!DOCTYPE metadata>` + snapshotMetadata, ""},
		{"legacy valid", `<metadata><versioning><snapshot><timestamp>20261219.110000</timestamp><buildNumber>2</buildNumber></snapshot></versioning></metadata>`, "1.0-20261219.110000-2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := snapshotPOMVersion(context.Background(), []byte(tc.data), Artifact{Group: "fixture", Name: "library", Version: "1.0-SNAPSHOT"}, DefaultMaxDepth)
			if got != tc.want || (err != nil) != (tc.want == "") {
				t.Fatalf("got=%q err=%v", got, err)
			}
		})
	}
}

func TestSnapshotLatestPOMAndStableTie(t *testing.T) {
	const entries = `<metadata><versioning><snapshotVersions>
<snapshotVersion><extension>pom</extension><value>1.0-20261219.100000-1</value><updated>20261219100000</updated></snapshotVersion>
<snapshotVersion><extension>pom</extension><value>1.0-20261219.110000-2</value><updated>20261219110000</updated></snapshotVersion>
<snapshotVersion><extension>pom</extension><value>1.0-20261219.120000-3</value><updated>20261219110000</updated></snapshotVersion>
</snapshotVersions></versioning></metadata>`
	got, err := snapshotPOMVersion(context.Background(), []byte(entries), Artifact{Group: "fixture", Name: "library", Version: "1.0-SNAPSHOT"}, DefaultMaxDepth)
	if err != nil || got != "1.0-20261219.110000-2" {
		t.Fatalf("latest selection/tie changed: %q %v", got, err)
	}
}
