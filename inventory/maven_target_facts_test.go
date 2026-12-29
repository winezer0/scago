package inventory

import (
	"encoding/json"
	"testing"
)

func TestMavenTargetFactsOwnershipAndValidation(t *testing.T) {
	version := "22.04"
	empty := ""
	input := MavenEnvironment{JVMBitness: 32, LinuxRelease: &MavenLinuxRelease{ID: "ubuntu", VersionID: &version, IDLike: []string{"debian"}}}
	snapshot := input.Clone()
	*input.LinuxRelease.VersionID = "24.04"
	input.LinuxRelease.IDLike[0] = "other"
	if *snapshot.LinuxRelease.VersionID != "22.04" || snapshot.LinuxRelease.IDLike[0] != "debian" || snapshot.Equal(input) {
		t.Fatal("release snapshot was shared")
	}
	for _, target := range []MavenEnvironment{{}, snapshot, {LinuxRelease: &MavenLinuxRelease{}}, {JVMBitness: 64}, {LinuxRelease: &MavenLinuxRelease{ID: "ubuntu", VersionAbsent: true}}, {LinuxRelease: &MavenLinuxRelease{ID: "ubuntu", VersionID: &empty, IDLike: []string{}}}} {
		data, err := json.Marshal(Environment{Maven: target})
		if err != nil {
			t.Fatal(err)
		}
		var read Environment
		if err := json.Unmarshal(data, &read); err != nil || !read.Maven.Equal(target) {
			t.Fatalf("target roundtrip failed: %s %v", data, err)
		}
		if err := target.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	if (MavenEnvironment{}).Equal(MavenEnvironment{LinuxRelease: &MavenLinuxRelease{}}) {
		t.Fatal("unknown and absent release collapsed")
	}
	if (MavenEnvironment{LinuxRelease: &MavenLinuxRelease{ID: "ubuntu"}}).Equal(MavenEnvironment{LinuxRelease: &MavenLinuxRelease{ID: "ubuntu", IDLike: []string{}}}) {
		t.Fatal("unknown and absent likenesses collapsed")
	}
	for _, target := range []MavenEnvironment{{JVMBitness: 16}, {LinuxRelease: &MavenLinuxRelease{ID: "bad ID"}}, {LinuxRelease: &MavenLinuxRelease{ID: "ubuntu", IDLike: []string{"bad id"}}}, {LinuxRelease: &MavenLinuxRelease{VersionID: &version}}, {LinuxRelease: &MavenLinuxRelease{ID: "ubuntu", VersionID: &version, VersionAbsent: true}}, {LinuxRelease: &MavenLinuxRelease{ID: "ubuntu", VersionID: func() *string { bad := "bad\nversion"; return &bad }()}}} {
		if err := target.Validate(); err == nil {
			t.Fatalf("invalid facts accepted: %+v", target)
		}
	}
}
